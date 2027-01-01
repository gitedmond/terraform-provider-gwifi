// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/netip"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &LANResource{}
	_ resource.ResourceWithConfigure   = &LANResource{}
	_ resource.ResourceWithImportState = &LANResource{}
)

type LANResource struct {
	client *foyer.Client
}

type lanResourceModel struct {
	ID            types.String `tfsdk:"id"`
	IPAddress     types.String `tfsdk:"ip_address"`
	Netmask       types.String `tfsdk:"netmask"`
	DhcpPoolBegin types.String `tfsdk:"dhcp_pool_begin"`
	DhcpPoolEnd   types.String `tfsdk:"dhcp_pool_end"`
}

func NewLANResource() resource.Resource { return &LANResource{} }

func (r *LANResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_lan"
}

func (r *LANResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Wifi / Nest Wifi router LAN subnet and DHCP pool (`NetworkSettingsService/UpdateLanAddresses`). Validates that the netmask is contiguous and that `dhcp_pool_begin`..`dhcp_pool_end` lie inside the subnet.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"ip_address":      schema.StringAttribute{Required: true, MarkdownDescription: "Router LAN IPv4 address (e.g. `192.168.86.1`)."},
			"netmask":         schema.StringAttribute{Required: true, MarkdownDescription: "Contiguous IPv4 subnet mask (e.g. `255.255.255.0`)."},
			"dhcp_pool_begin": schema.StringAttribute{Required: true, MarkdownDescription: "First IPv4 address in the DHCP lease pool."},
			"dhcp_pool_end":   schema.StringAttribute{Required: true, MarkdownDescription: "Last IPv4 address in the DHCP lease pool."},
		},
	}
}

func (r *LANResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*foyer.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *foyer.Client, got %T", req.ProviderData))
		return
	}
	r.client = client
}

func validateLANConfig(ipStr, maskStr, beginStr, endStr string) (string, string, string, string, diag.Diagnostics) {
	var diags diag.Diagnostics
	ip, err := netip.ParseAddr(ipStr)
	if err != nil || !ip.Is4() {
		diags.AddError("Invalid router IPv4 address", fmt.Sprintf("%q is not a valid IPv4 address", ipStr))
	}
	mask, err := netip.ParseAddr(maskStr)
	if err != nil || !mask.Is4() {
		diags.AddError("Invalid IPv4 netmask", fmt.Sprintf("%q is not a valid IPv4 netmask", maskStr))
	}
	begin, err := netip.ParseAddr(beginStr)
	if err != nil || !begin.Is4() {
		diags.AddError("Invalid DHCP pool begin", fmt.Sprintf("%q is not a valid IPv4 address", beginStr))
	}
	end, err := netip.ParseAddr(endStr)
	if err != nil || !end.Is4() {
		diags.AddError("Invalid DHCP pool end", fmt.Sprintf("%q is not a valid IPv4 address", endStr))
	}
	if diags.HasError() {
		return "", "", "", "", diags
	}

	m4 := mask.As4()
	m32 := binary.BigEndian.Uint32(m4[:])
	inv := ^m32
	if m32 == 0 || (inv&(inv+1)) != 0 {
		diags.AddError("Non-contiguous netmask", fmt.Sprintf("%q is not a contiguous CIDR netmask", maskStr))
		return "", "", "", "", diags
	}
	ones := 0
	for tmp := m32; tmp != 0; tmp <<= 1 {
		if tmp&0x80000000 != 0 {
			ones++
		}
	}
	prefix := netip.PrefixFrom(ip, ones).Masked()

	b4, e4 := begin.As4(), end.As4()
	if binary.BigEndian.Uint32(b4[:]) > binary.BigEndian.Uint32(e4[:]) {
		diags.AddError("Invalid DHCP range", fmt.Sprintf("dhcp_pool_begin (%s) cannot exceed dhcp_pool_end (%s)", begin, end))
	}
	if !prefix.Contains(begin) || !prefix.Contains(end) {
		diags.AddError("DHCP pool outside subnet", fmt.Sprintf("DHCP pool %s-%s must lie inside subnet %s", begin, end, prefix))
	}
	return ip.String(), mask.String(), begin.String(), end.String(), diags
}

func (r *LANResource) readIntoState(ctx context.Context, state *lanResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		diags.AddError("Error reading Google Wifi LAN settings", err.Error())
		return diags
	}
	state.ID = types.StringValue(g.ID)
	if g.GroupSettings != nil && g.GroupSettings.LanSettings != nil {
		ls := g.GroupSettings.LanSettings
		state.IPAddress = types.StringValue(ls.IPAddress)
		state.Netmask = types.StringValue(ls.Netmask)
		state.DhcpPoolBegin = types.StringValue(ls.DhcpPoolBegin)
		state.DhcpPoolEnd = types.StringValue(ls.DhcpPoolEnd)
	}
	return diags
}

func (r *LANResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan lanResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ip, mask, begin, end, diags := validateLANConfig(
		plan.IPAddress.ValueString(), plan.Netmask.ValueString(),
		plan.DhcpPoolBegin.ValueString(), plan.DhcpPoolEnd.ValueString(),
	)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SetLANAddresses(ctx, ip, mask, begin, end); err != nil {
		resp.Diagnostics.AddError("Error updating LAN settings", err.Error())
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *LANResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state lanResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *LANResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan lanResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ip, mask, begin, end, diags := validateLANConfig(
		plan.IPAddress.ValueString(), plan.Netmask.ValueString(),
		plan.DhcpPoolBegin.ValueString(), plan.DhcpPoolEnd.ValueString(),
	)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SetLANAddresses(ctx, ip, mask, begin, end); err != nil {
		resp.Diagnostics.AddError("Error updating LAN settings", err.Error())
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *LANResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Never reset the router LAN subnet on destroy to prevent disconnecting clients.
}

func (r *LANResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
