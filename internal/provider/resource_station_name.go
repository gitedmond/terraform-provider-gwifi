// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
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
	_ resource.Resource                = &StationNameResource{}
	_ resource.ResourceWithConfigure   = &StationNameResource{}
	_ resource.ResourceWithImportState = &StationNameResource{}
)

type StationNameResource struct {
	client *foyer.Client
}

type stationNameModel struct {
	ID           types.String `tfsdk:"id"`
	StationID    types.String `tfsdk:"station_id"`
	FriendlyName types.String `tfsdk:"friendly_name"`
}

func NewStationNameResource() resource.Resource { return &StationNameResource{} }

func (r *StationNameResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_station_name"
}

func (r *StationNameResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Declaratively assigns a friendly device name to a LAN client station (`StationsService/UpdateStationName`).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"station_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Target client station UUID. Changing forces replacement.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"friendly_name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Human-readable name displayed in Google Home / gwifi.",
			},
		},
	}
}

func (r *StationNameResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *StationNameResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan stationNameModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := strings.TrimSpace(plan.FriendlyName.ValueString())
	if name == "" {
		resp.Diagnostics.AddError("Invalid friendly_name", "friendly_name cannot be empty")
		return
	}
	if err := r.client.RenameStation(ctx, plan.StationID.ValueString(), name); err != nil {
		resp.Diagnostics.AddError("Error renaming station", err.Error())
		return
	}
	gid, err := r.client.ResolveGroupID(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving group ID", err.Error())
		return
	}
	plan.ID = types.StringValue(fmt.Sprintf("%s/%s", gid, plan.StationID.ValueString()))
	plan.FriendlyName = types.StringValue(name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *StationNameResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state stationNameModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	gid, err := r.client.ResolveGroupID(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving group ID", err.Error())
		return
	}
	stations, err := r.client.GetStations(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error listing stations", err.Error())
		return
	}
	sid := state.StationID.ValueString()
	for _, st := range stations {
		if st.ID == sid {
			state.ID = types.StringValue(fmt.Sprintf("%s/%s", gid, sid))
			state.FriendlyName = types.StringValue(st.FriendlyName)
			resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			return
		}
	}
	resp.State.RemoveResource(ctx)
}

func (r *StationNameResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan stationNameModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	name := strings.TrimSpace(plan.FriendlyName.ValueString())
	if name == "" {
		resp.Diagnostics.AddError("Invalid friendly_name", "friendly_name cannot be empty")
		return
	}
	if err := r.client.RenameStation(ctx, plan.StationID.ValueString(), name); err != nil {
		resp.Diagnostics.AddError("Error renaming station", err.Error())
		return
	}
	plan.FriendlyName = types.StringValue(name)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *StationNameResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Removing from Terraform state leaves the device's current label untouched.
}

func (r *StationNameResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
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
