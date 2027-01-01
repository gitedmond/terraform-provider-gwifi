// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &GroupDataSource{}
	_ datasource.DataSourceWithConfigure = &GroupDataSource{}
)

type GroupDataSource struct {
	client *foyer.Client
}

type accessPointModel struct {
	ID              types.String `tfsdk:"id"`
	IsGroupRoot     types.Bool   `tfsdk:"is_group_root"`
	IsBridged       types.Bool   `tfsdk:"is_bridged"`
	HardwareType    types.String `tfsdk:"hardware_type"`
	FirmwareVersion types.String `tfsdk:"firmware_version"`
	IPAddress       types.String `tfsdk:"ip_address"`
	RoomName        types.String `tfsdk:"room_name"`
}

type groupDataSourceModel struct {
	ID              types.String       `tfsdk:"id"`
	GroupID         types.String       `tfsdk:"group_id"`
	HgsStructureID  types.String       `tfsdk:"hgs_structure_id"`
	SSID            types.String       `tfsdk:"ssid"`
	WANIP           types.String       `tfsdk:"wan_ip"`
	LANIP           types.String       `tfsdk:"lan_ip"`
	FirmwareVersion types.String       `tfsdk:"firmware_version"`
	RootAPID        types.String       `tfsdk:"root_ap_id"`
	AccessPoints    []accessPointModel `tfsdk:"access_points"`
}

func NewGroupDataSource() datasource.DataSource {
	return &GroupDataSource{}
}

func (d *GroupDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_group"
}

func (d *GroupDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Read-only summary of the active Google Wifi / Nest Wifi mesh group, including its Home Graph structure ID, WAN/LAN IP, SSID, firmware, and access points.",
		Attributes: map[string]schema.Attribute{
			"id":               schema.StringAttribute{Computed: true},
			"group_id":         schema.StringAttribute{Computed: true, MarkdownDescription: "Google Wifi group UUID."},
			"hgs_structure_id": schema.StringAttribute{Computed: true, MarkdownDescription: "Home Graph structure ID used by `UsersService` preferences."},
			"ssid":             schema.StringAttribute{Computed: true, MarkdownDescription: "Primary Wi-Fi SSID."},
			"wan_ip":           schema.StringAttribute{Computed: true, MarkdownDescription: "Current WAN IPv4 address."},
			"lan_ip":           schema.StringAttribute{Computed: true, MarkdownDescription: "Current router LAN IPv4 address."},
			"firmware_version": schema.StringAttribute{Computed: true, MarkdownDescription: "Group firmware version."},
			"root_ap_id":       schema.StringAttribute{Computed: true, MarkdownDescription: "ID of the primary/root access point."},
			"access_points": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Access points belonging to this mesh group.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":               schema.StringAttribute{Computed: true},
						"is_group_root":    schema.BoolAttribute{Computed: true},
						"is_bridged":       schema.BoolAttribute{Computed: true},
						"hardware_type":    schema.StringAttribute{Computed: true},
						"firmware_version": schema.StringAttribute{Computed: true},
						"ip_address":       schema.StringAttribute{Computed: true},
						"room_name":        schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *GroupDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*foyer.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected DataSource Configure Type", fmt.Sprintf("Expected *foyer.Client, got %T", req.ProviderData))
		return
	}
	d.client = client
}

func (d *GroupDataSource) Read(ctx context.Context, _ datasource.ReadRequest, resp *datasource.ReadResponse) {
	g, err := d.client.GetGroup(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading Google Wifi group", err.Error())
		return
	}

	var ssid, wanIP, lanIP, fw string
	if g.GroupSettings != nil {
		if g.GroupSettings.WlanSettings != nil {
			ssid = g.GroupSettings.WlanSettings.PrimarySsid
			if ssid == "" {
				ssid = g.GroupSettings.WlanSettings.Ssid
			}
		}
		if g.GroupSettings.LanSettings != nil {
			lanIP = g.GroupSettings.LanSettings.IPAddress
		}
	}
	if g.GroupProperties != nil {
		if g.GroupProperties.WanProperties != nil {
			wanIP = g.GroupProperties.WanProperties.IPAddress
		}
		if g.GroupProperties.OtherProperties != nil {
			fw = g.GroupProperties.OtherProperties.FirmwareVersion
		}
	}

	aps := make([]accessPointModel, 0, len(g.AccessPoints))
	for _, ap := range g.AccessPoints {
		m := accessPointModel{
			ID: types.StringValue(ap.ID),
		}
		if ap.AccessPointProperties != nil {
			m.IsGroupRoot = types.BoolValue(ap.AccessPointProperties.IsGroupRoot)
			m.IsBridged = types.BoolValue(ap.AccessPointProperties.IsBridged)
			m.HardwareType = types.StringValue(ap.AccessPointProperties.HardwareType)
			m.FirmwareVersion = types.StringValue(ap.AccessPointProperties.FirmwareVersion)
			m.IPAddress = types.StringValue(ap.AccessPointProperties.IPAddress)
			if fw == "" && ap.AccessPointProperties.FirmwareVersion != "" {
				fw = ap.AccessPointProperties.FirmwareVersion
			}
		} else {
			m.IsGroupRoot = types.BoolValue(false)
			m.IsBridged = types.BoolValue(false)
			m.HardwareType = types.StringValue("")
			m.FirmwareVersion = types.StringValue("")
			m.IPAddress = types.StringValue("")
		}
		room := ""
		if ap.AccessPointSettings != nil && ap.AccessPointSettings.AccessPointOtherSettings != nil && ap.AccessPointSettings.AccessPointOtherSettings.RoomData != nil {
			room = ap.AccessPointSettings.AccessPointOtherSettings.RoomData.Name
		}
		m.RoomName = types.StringValue(room)
		aps = append(aps, m)
	}

	state := groupDataSourceModel{
		ID:              types.StringValue(g.ID),
		GroupID:         types.StringValue(g.ID),
		HgsStructureID:  types.StringValue(g.HgsStructureID),
		SSID:            types.StringValue(ssid),
		WANIP:           types.StringValue(wanIP),
		LANIP:           types.StringValue(lanIP),
		FirmwareVersion: types.StringValue(fw),
		RootAPID:        types.StringValue(g.RootAPID()),
		AccessPoints:    aps,
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
