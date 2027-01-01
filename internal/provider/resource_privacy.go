// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"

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
	_ resource.Resource                = &PrivacyResource{}
	_ resource.ResourceWithConfigure   = &PrivacyResource{}
	_ resource.ResourceWithImportState = &PrivacyResource{}
)

type PrivacyResource struct {
	client *foyer.Client
}

type privacyModel struct {
	ID             types.String `tfsdk:"id"`
	CloudServices  types.Bool   `tfsdk:"cloud_services"`
	AnonymousStats types.Bool   `tfsdk:"anonymous_stats"`
	NlosStats      types.Bool   `tfsdk:"nlos_stats"`
}

func NewPrivacyResource() resource.Resource { return &PrivacyResource{} }

func (r *PrivacyResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_privacy"
}

func (r *PrivacyResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Wifi cloud services & telemetry opt-in flags (`UtilityService/UpdateDataCollection`). Partial-safe: omitted attributes are left untouched.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"cloud_services":  schema.BoolAttribute{Optional: true, MarkdownDescription: "Background cloud services opt-in (`background_data_collection_opt_in`)."},
			"anonymous_stats": schema.BoolAttribute{Optional: true, MarkdownDescription: "Anonymous usage statistics opt-in (`anonymous_stats_opt_in`)."},
			"nlos_stats":      schema.BoolAttribute{Optional: true, MarkdownDescription: "Nest/Wi-Fi diagnostic stats opt-in (`nlos_stats_opt_in`)."},
		},
	}
}

func (r *PrivacyResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func boolPtr(v types.Bool) *bool {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	b := v.ValueBool()
	return &b
}

func (r *PrivacyResource) readIntoState(ctx context.Context, state *privacyModel, fillAll bool) diag.Diagnostics {
	var diags diag.Diagnostics
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		diags.AddError("Error reading Google Wifi privacy settings", err.Error())
		return diags
	}
	state.ID = types.StringValue(g.ID)
	if g.GroupSettings != nil && g.GroupSettings.OtherSettings != nil && g.GroupSettings.OtherSettings.DataCollectionSettings != nil {
		dc := g.GroupSettings.OtherSettings.DataCollectionSettings
		if dc.BackgroundDataCollectionOptIn != nil && (fillAll || !state.CloudServices.IsNull()) {
			state.CloudServices = types.BoolValue(*dc.BackgroundDataCollectionOptIn)
		}
		if dc.AnonymousStatsOptIn != nil && (fillAll || !state.AnonymousStats.IsNull()) {
			state.AnonymousStats = types.BoolValue(*dc.AnonymousStatsOptIn)
		}
		if dc.NlosStatsOptIn != nil && (fillAll || !state.NlosStats.IsNull()) {
			state.NlosStats = types.BoolValue(*dc.NlosStatsOptIn)
		}
	}
	return diags
}

func (r *PrivacyResource) apply(ctx context.Context, plan *privacyModel) diag.Diagnostics {
	var diags diag.Diagnostics
	cs, as, ns := boolPtr(plan.CloudServices), boolPtr(plan.AnonymousStats), boolPtr(plan.NlosStats)
	if cs == nil && as == nil && ns == nil {
		diags.AddError("Empty privacy configuration", "Specify at least one of cloud_services, anonymous_stats, or nlos_stats")
		return diags
	}
	if err := r.client.SetPrivacy(ctx, cs, as, ns); err != nil {
		diags.AddError("Error updating privacy settings", err.Error())
		return diags
	}
	diags.Append(r.readIntoState(ctx, plan, false)...)
	return diags
}

func (r *PrivacyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan privacyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PrivacyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state privacyModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fillAll := state.CloudServices.IsNull() && state.AnonymousStats.IsNull() && state.NlosStats.IsNull()
	resp.Diagnostics.Append(r.readIntoState(ctx, &state, fillAll)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PrivacyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan privacyModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PrivacyResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Removing from Terraform state leaves privacy settings untouched.
}

func (r *PrivacyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
