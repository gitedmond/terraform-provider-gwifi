// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"net/netip"
	"strings"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &StaticIPResource{}
	_ resource.ResourceWithConfigure   = &StaticIPResource{}
	_ resource.ResourceWithImportState = &StaticIPResource{}
)

type StaticIPResource struct {
	client *foyer.Client
}

type staticIPResourceModel struct {
	ID        types.String `tfsdk:"id"`
	StationID types.String `tfsdk:"station_id"`
	IPAddress types.String `tfsdk:"ip_address"`
}

func NewStaticIPResource() resource.Resource { return &StaticIPResource{} }

func (r *StaticIPResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_static_ip"
}

func (r *StaticIPResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a DHCP static IPv4 reservation for a station (`StationsService/UpdateStationStaticIp`).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Composite resource ID (`<group_id>/<station_id>`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"station_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Target client station UUID (from `data.gwifi_stations`). Changing forces replacement.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ip_address": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Static IPv4 address reserved for the station.",
			},
		},
	}
}

func (r *StaticIPResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *StaticIPResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan staticIPResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	addr, err := netip.ParseAddr(plan.IPAddress.ValueString())
	if err != nil || !addr.Is4() {
		resp.Diagnostics.AddError("Invalid IPv4 address", fmt.Sprintf("%q is not a valid IPv4 address", plan.IPAddress.ValueString()))
		return
	}
	if err := r.client.SetStaticIP(ctx, plan.StationID.ValueString(), addr.String(), false); err != nil {
		resp.Diagnostics.AddError("Error creating static IP reservation", err.Error())
		return
	}
	gid, err := r.client.ResolveGroupID(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving group ID", err.Error())
		return
	}
	plan.ID = types.StringValue(fmt.Sprintf("%s/%s", gid, plan.StationID.ValueString()))
	plan.IPAddress = types.StringValue(addr.String())
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *StaticIPResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state staticIPResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading static IP reservations", err.Error())
		return
	}
	sid := state.StationID.ValueString()
	for _, m := range g.NormalizedStaticIPs() {
		if m.StationID == sid {
			state.ID = types.StringValue(fmt.Sprintf("%s/%s", g.ID, sid))
			state.IPAddress = types.StringValue(m.IPAddress)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}
	// Reservation no longer exists on router — drift removal triggers recreation.
	resp.State.RemoveResource(ctx)
}

func (r *StaticIPResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan staticIPResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	addr, err := netip.ParseAddr(plan.IPAddress.ValueString())
	if err != nil || !addr.Is4() {
		resp.Diagnostics.AddError("Invalid IPv4 address", fmt.Sprintf("%q is not a valid IPv4 address", plan.IPAddress.ValueString()))
		return
	}
	if err := r.client.SetStaticIP(ctx, plan.StationID.ValueString(), addr.String(), false); err != nil {
		resp.Diagnostics.AddError("Error updating static IP reservation", err.Error())
		return
	}
	plan.IPAddress = types.StringValue(addr.String())
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *StaticIPResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state staticIPResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SetStaticIP(ctx, state.StationID.ValueString(), "", true); err != nil {
		resp.Diagnostics.AddError("Error deleting static IP reservation", err.Error())
		return
	}
}

func (r *StaticIPResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Accept either "<group_id>/<station_id>" or plain "<station_id>".
	raw := strings.TrimSpace(req.ID)
	sid := raw
	if idx := strings.LastIndexByte(raw, '/'); idx >= 0 {
		sid = raw[idx+1:]
	}
	if sid == "" {
		resp.Diagnostics.AddError("Invalid import ID", "Expected '<station_id>' or '<group_id>/<station_id>'")
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("station_id"), sid)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), raw)...)
}
