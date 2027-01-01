// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"strings"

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
	_ resource.Resource                = &GuestWiFiResource{}
	_ resource.ResourceWithConfigure   = &GuestWiFiResource{}
	_ resource.ResourceWithImportState = &GuestWiFiResource{}
)

type GuestWiFiResource struct {
	client *foyer.Client
}

type guestWiFiModel struct {
	ID               types.String `tfsdk:"id"`
	Enabled          types.Bool   `tfsdk:"enabled"`
	SSID             types.String `tfsdk:"ssid"`
	PSK              types.String `tfsdk:"psk"`
	SharedStationIDs types.List   `tfsdk:"shared_station_ids"`
}

func NewGuestWiFiResource() resource.Resource { return &GuestWiFiResource{} }

func (r *GuestWiFiResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_guest_wifi"
}

func (r *GuestWiFiResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages Google Wifi / Nest Wifi Guest Wi-Fi (`NetworkSettingsService/UpdateGuestWirelessConfig`).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"enabled": schema.BoolAttribute{
				Required:            true,
				MarkdownDescription: "Whether Guest Wi-Fi is enabled.",
			},
			"ssid": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Guest Wi-Fi SSID (1..32 UTF-8 bytes; required when `enabled = true`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"psk": schema.StringAttribute{
				Optional:            true,
				Sensitive:           true,
				MarkdownDescription: "Guest Wi-Fi passphrase (8..63 ASCII characters, or omit for open guest network). Write-only — Foyer does not echo PSKs in `GET /v2/groups`.",
			},
			"shared_station_ids": schema.ListAttribute{
				ElementType:         types.StringType,
				Optional:            true,
				MarkdownDescription: "Optional list of LAN station UUIDs accessible from the Guest network (e.g. Chromecast/printers).",
			},
		},
	}
}

func (r *GuestWiFiResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func validateGuestWiFi(enabled bool, ssid, psk string) diag.Diagnostics {
	var diags diag.Diagnostics
	ssid = strings.TrimSpace(ssid)
	if enabled || ssid != "" {
		if len(ssid) < 1 || len(ssid) > 32 {
			diags.AddError("Invalid Guest SSID", "Guest SSID must be 1..32 UTF-8 bytes when enabled")
		}
	}
	if psk != "" {
		if len(psk) < 8 || len(psk) > 63 {
			diags.AddError("Invalid Guest PSK", "Guest Wi-Fi passphrase must be 8..63 printable ASCII characters")
		}
		for i := 0; i < len(psk); i++ {
			if psk[i] < 0x20 || psk[i] > 0x7E {
				diags.AddError("Invalid Guest PSK", "Guest Wi-Fi passphrase must contain printable ASCII characters only")
				break
			}
		}
	}
	return diags
}

func (r *GuestWiFiResource) readIntoState(ctx context.Context, state *guestWiFiModel) diag.Diagnostics {
	var diags diag.Diagnostics
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		diags.AddError("Error reading Guest Wi-Fi settings", err.Error())
		return diags
	}
	state.ID = types.StringValue(g.ID)
	if g.GroupSettings != nil && g.GroupSettings.GuestWirelessSettings != nil {
		gw := g.GroupSettings.GuestWirelessSettings
		state.Enabled = types.BoolValue(gw.Enabled)
		ssid := gw.GuestSsid
		if ssid == "" {
			ssid = gw.Ssid
		}
		state.SSID = types.StringValue(ssid)
		if !state.SharedStationIDs.IsNull() {
			list := gw.SharedStationIDs
			if list == nil {
				list = []string{}
			}
			l, d := types.ListValueFrom(ctx, types.StringType, list)
			diags.Append(d...)
			state.SharedStationIDs = l
		}
	}
	return diags
}

func (r *GuestWiFiResource) applyPlan(ctx context.Context, plan *guestWiFiModel) diag.Diagnostics {
	var diags diag.Diagnostics
	ssid := strings.TrimSpace(plan.SSID.ValueString())
	psk := plan.PSK.ValueString()
	diags.Append(validateGuestWiFi(plan.Enabled.ValueBool(), ssid, psk)...)
	if diags.HasError() {
		return diags
	}
	var shared []string
	if !plan.SharedStationIDs.IsNull() && !plan.SharedStationIDs.IsUnknown() {
		diags.Append(plan.SharedStationIDs.ElementsAs(ctx, &shared, false)...)
		if diags.HasError() {
			return diags
		}
	}
	if err := r.client.SetGuestWiFi(ctx, plan.Enabled.ValueBool(), ssid, psk, shared); err != nil {
		diags.AddError("Error updating Guest Wi-Fi", err.Error())
		return diags
	}
	diags.Append(r.readIntoState(ctx, plan)...)
	return diags
}

func (r *GuestWiFiResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan guestWiFiModel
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

func (r *GuestWiFiResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state guestWiFiModel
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

func (r *GuestWiFiResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan guestWiFiModel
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

func (r *GuestWiFiResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state guestWiFiModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if state.Enabled.ValueBool() {
		if err := r.client.SetGuestWiFi(ctx, false, state.SSID.ValueString(), "", nil); err != nil {
			resp.Diagnostics.AddError("Error disabling Guest Wi-Fi on destroy", err.Error())
			return
		}
	}
}

func (r *GuestWiFiResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
