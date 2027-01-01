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
	_ resource.Resource                = &NetworkFeaturesResource{}
	_ resource.ResourceWithConfigure   = &NetworkFeaturesResource{}
	_ resource.ResourceWithImportState = &NetworkFeaturesResource{}
)

type NetworkFeaturesResource struct {
	client *foyer.Client
}

type networkFeaturesModel struct {
	ID             types.String `tfsdk:"id"`
	IPv6           types.Bool   `tfsdk:"ipv6"`
	UPnP           types.Bool   `tfsdk:"upnp"`
	WPA3           types.Bool   `tfsdk:"wpa3"`
	Bandwidth160   types.Bool   `tfsdk:"bandwidth_160mhz"`
	BridgeMode     types.Bool   `tfsdk:"bridge_mode"`
	MeshEnabled    types.Bool   `tfsdk:"mesh_enabled"`
	LocalSpeedTest types.Bool   `tfsdk:"local_speedtest"`
}

func NewNetworkFeaturesResource() resource.Resource { return &NetworkFeaturesResource{} }

func (r *NetworkFeaturesResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network_features"
}

func (r *NetworkFeaturesResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Wifi / Nest Wifi network feature flags (IPv6, UPnP, WPA3, 160 MHz spectrum, Bridge Mode, Mesh, Local Speed Test). Partial-safe: omitted attributes are left untouched.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"ipv6":             schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable IPv6 (`UpdateIpv6Config`)."},
			"upnp":             schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable UPnP (`UpdateUpnpConfig`)."},
			"wpa3":             schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable WPA3 transition mode (`UpdateWpa3`)."},
			"bandwidth_160mhz": schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable 160 MHz 5 GHz channel width (`UpdateSpectrumConfig`)."},
			"bridge_mode":      schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable Bridge Mode on a standalone root AP (`UpdateBridgeMode`)."},
			"mesh_enabled":     schema.BoolAttribute{Optional: true, MarkdownDescription: "Ensure mesh network configuration is enabled (`UpdateMeshNetwork`)."},
			"local_speedtest":  schema.BoolAttribute{Optional: true, MarkdownDescription: "Enable local speed test server on the root AP (`EnableLocalSpeedTest`)."},
		},
	}
}

func (r *NetworkFeaturesResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *NetworkFeaturesResource) applyPlan(ctx context.Context, plan, prior *networkFeaturesModel) diag.Diagnostics {
	var diags diag.Diagnostics
	changed := func(cur, prev types.Bool) bool {
		if cur.IsNull() || cur.IsUnknown() {
			return false
		}
		if prior == nil || prev.IsNull() || prev.IsUnknown() {
			return true
		}
		return cur.ValueBool() != prev.ValueBool()
	}

	var pIPv6, pUPnP, pWPA3, p160, pBridge, pMesh, pLocal types.Bool
	if prior != nil {
		pIPv6, pUPnP, pWPA3, p160, pBridge, pMesh, pLocal =
			prior.IPv6, prior.UPnP, prior.WPA3, prior.Bandwidth160, prior.BridgeMode, prior.MeshEnabled, prior.LocalSpeedTest
	}

	if changed(plan.IPv6, pIPv6) {
		if err := r.client.SetIPv6(ctx, plan.IPv6.ValueBool()); err != nil {
			diags.AddError("Error updating IPv6", err.Error())
			return diags
		}
	}
	if changed(plan.UPnP, pUPnP) {
		if err := r.client.SetUPnP(ctx, plan.UPnP.ValueBool()); err != nil {
			diags.AddError("Error updating UPnP", err.Error())
			return diags
		}
	}
	if changed(plan.WPA3, pWPA3) {
		if err := r.client.SetWPA3(ctx, plan.WPA3.ValueBool()); err != nil {
			diags.AddError("Error updating WPA3", err.Error())
			return diags
		}
	}
	if changed(plan.Bandwidth160, p160) {
		if err := r.client.Set160MHz(ctx, plan.Bandwidth160.ValueBool()); err != nil {
			diags.AddError("Error updating 160 MHz spectrum setting", err.Error())
			return diags
		}
	}
	if changed(plan.BridgeMode, pBridge) {
		if err := r.client.SetBridgeMode(ctx, plan.BridgeMode.ValueBool()); err != nil {
			diags.AddError("Error updating Bridge Mode", err.Error())
			return diags
		}
	}
	if changed(plan.MeshEnabled, pMesh) && plan.MeshEnabled.ValueBool() {
		if err := r.client.UpdateMeshNetwork(ctx); err != nil {
			diags.AddError("Error updating mesh network", err.Error())
			return diags
		}
	}
	if changed(plan.LocalSpeedTest, pLocal) && plan.LocalSpeedTest.ValueBool() {
		if err := r.client.EnableLocalSpeedTest(ctx); err != nil {
			diags.AddError("Error enabling local speed test", err.Error())
			return diags
		}
	}
	return diags
}

func (r *NetworkFeaturesResource) readIntoState(ctx context.Context, state *networkFeaturesModel, fillAll bool) diag.Diagnostics {
	var diags diag.Diagnostics
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		diags.AddError("Error reading Google Wifi network features", err.Error())
		return diags
	}
	state.ID = types.StringValue(g.ID)

	gs := g.GroupSettings
	if gs != nil && gs.WanSettings != nil {
		if fillAll || !state.IPv6.IsNull() {
			state.IPv6 = types.BoolValue(gs.WanSettings.IPv6Enabled)
		}
		if fillAll || !state.UPnP.IsNull() {
			state.UPnP = types.BoolValue(gs.WanSettings.UPnPEnabled)
		}
	}
	if gs != nil && gs.Wpa3Settings != nil {
		if fillAll || !state.WPA3.IsNull() {
			state.WPA3 = types.BoolValue(gs.Wpa3Settings.Enabled)
		}
	}
	if gs != nil {
		spec := gs.SpectrumSettings
		if spec == nil {
			spec = gs.SpectrumConfig
		}
		if spec != nil && (fillAll || !state.Bandwidth160.IsNull()) {
			if spec.Enable160Mhz != nil {
				state.Bandwidth160 = types.BoolValue(*spec.Enable160Mhz)
			} else if spec.Bandwidth160MhzEnabled != nil {
				state.Bandwidth160 = types.BoolValue(*spec.Bandwidth160MhzEnabled)
			}
		}
		if gs.OtherSettings != nil {
			if gs.OtherSettings.MeshEnabled != nil && (fillAll || !state.MeshEnabled.IsNull()) {
				state.MeshEnabled = types.BoolValue(*gs.OtherSettings.MeshEnabled)
			}
			if gs.OtherSettings.LocalSpeedTestEnabled != nil && (fillAll || !state.LocalSpeedTest.IsNull()) {
				state.LocalSpeedTest = types.BoolValue(*gs.OtherSettings.LocalSpeedTestEnabled)
			}
		}
	}
	if fillAll || !state.BridgeMode.IsNull() {
		state.BridgeMode = types.BoolValue(g.IsBridged())
	}
	return diags
}

func (r *NetworkFeaturesResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan networkFeaturesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.applyPlan(ctx, &plan, nil)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *NetworkFeaturesResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state networkFeaturesModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	// On freshly imported state (all feature fields null), populate all detected flags.
	fillAll := state.IPv6.IsNull() && state.UPnP.IsNull() && state.WPA3.IsNull() &&
		state.Bandwidth160.IsNull() && state.BridgeMode.IsNull() &&
		state.MeshEnabled.IsNull() && state.LocalSpeedTest.IsNull()
	resp.Diagnostics.Append(r.readIntoState(ctx, &state, fillAll)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *NetworkFeaturesResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior networkFeaturesModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.applyPlan(ctx, &plan, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.readIntoState(ctx, &plan, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *NetworkFeaturesResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
	// Singleton feature toggle set: removing from Terraform state leaves router features intact.
}

func (r *NetworkFeaturesResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
