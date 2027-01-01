// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"net/netip"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &DNSResource{}
	_ resource.ResourceWithConfigure   = &DNSResource{}
	_ resource.ResourceWithImportState = &DNSResource{}
)

type DNSResource struct {
	client *foyer.Client
}

type dnsResourceModel struct {
	ID              types.String `tfsdk:"id"`
	Mode            types.String `tfsdk:"mode"`
	IPv4Servers     types.List   `tfsdk:"ipv4_servers"`
	IPv6Servers     types.List   `tfsdk:"ipv6_servers"`
	RevertOnDestroy types.Bool   `tfsdk:"revert_on_destroy"`
}

func NewDNSResource() resource.Resource { return &DNSResource{} }

func (r *DNSResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_dns"
}

func (r *DNSResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Wifi / Nest Wifi DNS configuration (`NetworkSettingsService/UpdateDns`). Singleton per network group.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Google Wifi group ID.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"mode": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "DNS mode: `auto` (Google Public DNS), `isp`, or `custom`.",
				Validators:          []validator.String{stringvalidator.OneOf("auto", "isp", "custom")},
			},
			"ipv4_servers": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Custom IPv4 DNS server addresses (valid only when `mode = \"custom\"`).",
			},
			"ipv6_servers": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Custom IPv6 DNS server addresses (valid only when `mode = \"custom\"`).",
			},
			"revert_on_destroy": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "If `true` (default), destroying this resource reverts DNS mode to `auto`. Set to `false` to leave router DNS untouched on destroy.",
			},
		},
	}
}

func (r *DNSResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func validateDNSServers(ctx context.Context, mode string, v4List, v6List types.List) ([]string, []string, diag.Diagnostics) {
	var diags diag.Diagnostics
	var v4, v6 []string
	if !v4List.IsNull() && !v4List.IsUnknown() {
		diags.Append(v4List.ElementsAs(ctx, &v4, false)...)
	}
	if !v6List.IsNull() && !v6List.IsUnknown() {
		diags.Append(v6List.ElementsAs(ctx, &v6, false)...)
	}
	if diags.HasError() {
		return nil, nil, diags
	}
	for _, s := range v4 {
		addr, err := netip.ParseAddr(s)
		if err != nil || !addr.Is4() {
			diags.AddError("Invalid IPv4 DNS server", fmt.Sprintf("%q is not a valid IPv4 address", s))
		}
	}
	for _, s := range v6 {
		addr, err := netip.ParseAddr(s)
		if err != nil || !addr.Is6() {
			diags.AddError("Invalid IPv6 DNS server", fmt.Sprintf("%q is not a valid IPv6 address", s))
		}
	}
	if mode == "custom" && len(v4) == 0 && len(v6) == 0 {
		diags.AddError("Missing custom DNS servers", "mode=\"custom\" requires at least one entry in ipv4_servers or ipv6_servers")
	}
	if mode != "custom" && (len(v4) > 0 || len(v6) > 0) {
		diags.AddError("Unexpected DNS servers", fmt.Sprintf("ipv4_servers/ipv6_servers may only be set when mode=\"custom\", not %q", mode))
	}
	return v4, v6, diags
}

func (r *DNSResource) readIntoState(ctx context.Context, state *dnsResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		diags.AddError("Error reading Google Wifi DNS settings", err.Error())
		return diags
	}
	state.ID = types.StringValue(g.ID)

	var cfg *foyer.DNSConfig
	if g.GroupSettings != nil {
		if g.GroupSettings.WanSettings != nil && g.GroupSettings.WanSettings.DnsConfig != nil {
			cfg = g.GroupSettings.WanSettings.DnsConfig
		} else if g.GroupSettings.DnsSettings != nil {
			cfg = g.GroupSettings.DnsSettings
		}
	}
	if cfg == nil {
		state.Mode = types.StringValue("auto")
		return diags
	}

	rawMode := cfg.DnsMode
	if rawMode == "" {
		rawMode = cfg.Mode
	}
	mode := foyer.NormalizeDNSMode(rawMode)
	state.Mode = types.StringValue(mode)

	v4 := cfg.Servers
	if len(v4) == 0 {
		v4 = cfg.IPv4Servers
	}
	v6 := cfg.IPv6Servers
	if mode != "custom" {
		v4 = nil
		v6 = nil
	}

	if len(v4) > 0 {
		l, d := types.ListValueFrom(ctx, types.StringType, v4)
		diags.Append(d...)
		state.IPv4Servers = l
	} else if !state.IPv4Servers.IsNull() {
		l, d := types.ListValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		state.IPv4Servers = l
	}
	if len(v6) > 0 {
		l, d := types.ListValueFrom(ctx, types.StringType, v6)
		diags.Append(d...)
		state.IPv6Servers = l
	} else if !state.IPv6Servers.IsNull() {
		l, d := types.ListValueFrom(ctx, types.StringType, []string{})
		diags.Append(d...)
		state.IPv6Servers = l
	}
	return diags
}

func (r *DNSResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan dnsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v4, v6, diags := validateDNSServers(ctx, plan.Mode.ValueString(), plan.IPv4Servers, plan.IPv6Servers)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SetDNS(ctx, plan.Mode.ValueString(), v4, v6); err != nil {
		resp.Diagnostics.AddError("Error updating Google Wifi DNS", err.Error())
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DNSResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state dnsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.RevertOnDestroy.IsNull() {
		state.RevertOnDestroy = types.BoolValue(true)
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *DNSResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan dnsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	v4, v6, diags := validateDNSServers(ctx, plan.Mode.ValueString(), plan.IPv4Servers, plan.IPv6Servers)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SetDNS(ctx, plan.Mode.ValueString(), v4, v6); err != nil {
		resp.Diagnostics.AddError("Error updating Google Wifi DNS", err.Error())
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *DNSResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state dnsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.RevertOnDestroy.IsNull() || state.RevertOnDestroy.ValueBool() {
		if err := r.client.SetDNS(ctx, "auto", nil, nil); err != nil {
			resp.Diagnostics.AddError("Error reverting Google Wifi DNS to auto", err.Error())
			return
		}
	}
}

func (r *DNSResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
