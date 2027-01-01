// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"sort"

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
	_ resource.Resource                = &PreferencesResource{}
	_ resource.ResourceWithConfigure   = &PreferencesResource{}
	_ resource.ResourceWithImportState = &PreferencesResource{}
)

type PreferencesResource struct {
	client *foyer.Client
}

type preferencesModel struct {
	ID                       types.String `tfsdk:"id"`
	QosVideoConferencing     types.Bool   `tfsdk:"qos_video_conferencing"`
	QosGaming                types.Bool   `tfsdk:"qos_gaming"`
	QosVoip                  types.Bool   `tfsdk:"qos_voip"`
	NotifyNewDevice          types.Bool   `tfsdk:"notify_new_device"`
	NotifyNewDeviceGuest     types.Bool   `tfsdk:"notify_new_device_guest"`
	NotifyPskMismatch        types.Bool   `tfsdk:"notify_psk_mismatch"`
	NotifyOffline            types.Bool   `tfsdk:"notify_offline"`
	LabsSafeFilteringPrimary types.Bool   `tfsdk:"labs_safe_filtering_primary"`
	LabsSafeFilteringGuest   types.Bool   `tfsdk:"labs_safe_filtering_guest"`
	IspAccess                types.Bool   `tfsdk:"isp_access"`
	Afc                      types.Bool   `tfsdk:"afc"`
}

func NewPreferencesResource() resource.Resource { return &PreferencesResource{} }

func (r *PreferencesResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_preferences"
}

func (r *PreferencesResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Home Graph structure-level Wi-Fi preferences (`UsersService/GetUserPreferences` & `SetUserPreferences`): Preferred Activities QoS, Notifications, Wi-Fi Labs, ISP Access, and AFC. Partial-safe: omitted attributes are left untouched.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Home Graph structure ID (`hgsStructureId`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"qos_video_conferencing":      schema.BoolAttribute{Optional: true, MarkdownDescription: "Prioritize Video Conferencing traffic (selector `82`, category `919`)."},
			"qos_gaming":                  schema.BoolAttribute{Optional: true, MarkdownDescription: "Prioritize Gaming traffic (selector `82`, category `920`)."},
			"qos_voip":                    schema.BoolAttribute{Optional: true, MarkdownDescription: "Prioritize VoIP traffic (selector `82`, category `921`)."},
			"notify_new_device":           schema.BoolAttribute{Optional: true, MarkdownDescription: "Notify when a new device joins primary Wi-Fi (selector `99`, category `701`)."},
			"notify_new_device_guest":     schema.BoolAttribute{Optional: true, MarkdownDescription: "Notify when a new device joins guest Wi-Fi (selector `99`, category `702`)."},
			"notify_psk_mismatch":         schema.BoolAttribute{Optional: true, MarkdownDescription: "Notify on failed Wi-Fi password attempts (selector `99`, category `737`)."},
			"notify_offline":              schema.BoolAttribute{Optional: true, MarkdownDescription: "Notify when the network goes offline (selector `99`, category `941`)."},
			"labs_safe_filtering_primary": schema.BoolAttribute{Optional: true, MarkdownDescription: "Wi-Fi Labs safe filtering on primary network (selector `84`, category `1011`)."},
			"labs_safe_filtering_guest":   schema.BoolAttribute{Optional: true, MarkdownDescription: "Wi-Fi Labs safe filtering on guest network (selector `84`, category `1012`)."},
			"isp_access":                  schema.BoolAttribute{Optional: true, MarkdownDescription: "Allow ISP remote management access (selector `115`, category `1264`)."},
			"afc":                         schema.BoolAttribute{Optional: true, MarkdownDescription: "Automated Frequency Coordination 6 GHz setting (selector `142`, category `1588`)."},
		},
	}
}

func (r *PreferencesResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (m *preferencesModel) fieldRefs() map[string]*types.Bool {
	return map[string]*types.Bool{
		"qos_video_conferencing":      &m.QosVideoConferencing,
		"qos_gaming":                  &m.QosGaming,
		"qos_voip":                    &m.QosVoip,
		"notify_new_device":           &m.NotifyNewDevice,
		"notify_new_device_guest":     &m.NotifyNewDeviceGuest,
		"notify_psk_mismatch":         &m.NotifyPskMismatch,
		"notify_offline":              &m.NotifyOffline,
		"labs_safe_filtering_primary": &m.LabsSafeFilteringPrimary,
		"labs_safe_filtering_guest":   &m.LabsSafeFilteringGuest,
		"isp_access":                  &m.IspAccess,
		"afc":                         &m.Afc,
	}
}

func (r *PreferencesResource) applyPlan(ctx context.Context, plan *preferencesModel) diag.Diagnostics {
	var diags diag.Diagnostics
	refs := plan.fieldRefs()

	bySelector := make(map[int]map[int]bool)
	for attr, ptr := range refs {
		if ptr.IsNull() || ptr.IsUnknown() {
			continue
		}
		spec := foyer.PrefCategories[attr]
		if bySelector[spec.SelectorID] == nil {
			bySelector[spec.SelectorID] = make(map[int]bool)
		}
		bySelector[spec.SelectorID][spec.CategoryID] = ptr.ValueBool()
	}

	selIDs := make([]int, 0, len(bySelector))
	for sid := range bySelector {
		selIDs = append(selIDs, sid)
	}
	sort.Ints(selIDs)

	for _, selID := range selIDs {
		if err := r.client.SetUserPreferences(ctx, selID, bySelector[selID]); err != nil {
			diags.AddError(fmt.Sprintf("Error updating Home Graph preferences (selector %d)", selID), err.Error())
			return diags
		}
	}
	return r.readIntoState(ctx, plan, false)
}

func (r *PreferencesResource) readIntoState(ctx context.Context, state *preferencesModel, fillAll bool) diag.Diagnostics {
	var diags diag.Diagnostics
	sid, err := r.client.ResolveStructureID(ctx)
	if err != nil {
		diags.AddError("Error resolving Home Graph structure ID", err.Error())
		return diags
	}
	state.ID = types.StringValue(sid)

	refs := state.fieldRefs()
	selectorsNeeded := make(map[int]bool)
	for attr, ptr := range refs {
		if fillAll || !ptr.IsNull() {
			selectorsNeeded[foyer.PrefCategories[attr].SelectorID] = true
		}
	}

	selIDs := make([]int, 0, len(selectorsNeeded))
	for s := range selectorsNeeded {
		selIDs = append(selIDs, s)
	}
	sort.Ints(selIDs)

	liveValues := make(map[int]bool)
	for _, selID := range selIDs {
		items, supported, err := r.client.GetUserPreferences(ctx, selID)
		if err != nil {
			diags.AddError(fmt.Sprintf("Error reading Home Graph preferences (selector %d)", selID), err.Error())
			return diags
		}
		if !supported {
			continue
		}
		for _, it := range items {
			if it.Enabled != nil {
				liveValues[it.CategoryID] = *it.Enabled
			}
		}
	}

	for attr, ptr := range refs {
		spec := foyer.PrefCategories[attr]
		if val, ok := liveValues[spec.CategoryID]; ok {
			if fillAll || !ptr.IsNull() {
				*ptr = types.BoolValue(val)
			}
		}
	}
	return diags
}

func (r *PreferencesResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan preferencesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.applyPlan(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PreferencesResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state preferencesModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fillAll := true
	for _, ptr := range state.fieldRefs() {
		if !ptr.IsNull() {
			fillAll = false
			break
		}
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &state, fillAll)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *PreferencesResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan preferencesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.applyPlan(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PreferencesResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Removing from Terraform state leaves Home Graph preferences untouched.
}

func (r *PreferencesResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
