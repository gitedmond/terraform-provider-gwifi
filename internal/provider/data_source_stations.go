// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &StationsDataSource{}
	_ datasource.DataSourceWithConfigure = &StationsDataSource{}
)

type StationsDataSource struct {
	client *foyer.Client
}

type stationItemModel struct {
	StationID      types.String `tfsdk:"station_id"`
	FriendlyName   types.String `tfsdk:"friendly_name"`
	IPAddress      types.String `tfsdk:"ip_address"`
	MacAddress     types.String `tfsdk:"mac_address"`
	Connected      types.Bool   `tfsdk:"connected"`
	WirelessBand   types.String `tfsdk:"wireless_band"`
	ConnectionType types.String `tfsdk:"connection_type"`
	AccessPointID  types.String `tfsdk:"ap_id"`
}

type stationsDataSourceModel struct {
	ID            types.String       `tfsdk:"id"`
	NameFilter    types.String       `tfsdk:"name_filter"`
	MacFilter     types.String       `tfsdk:"mac_filter"`
	ConnectedOnly types.Bool         `tfsdk:"connected_only"`
	Stations      []stationItemModel `tfsdk:"stations"`
}

func NewStationsDataSource() datasource.DataSource {
	return &StationsDataSource{}
}

func (d *StationsDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_stations"
}

func (d *StationsDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Lists connected and known LAN client devices (stations) so you can reference devices by name or MAC instead of hardcoding `station_id` UUIDs.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{Computed: true},
			"name_filter": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Optional case-insensitive substring filter on `friendly_name`.",
			},
			"mac_filter": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Optional case-insensitive substring filter on `mac_address`.",
			},
			"connected_only": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "If `true`, return only currently connected stations.",
			},
			"stations": schema.ListNestedAttribute{
				Computed:            true,
				MarkdownDescription: "Matching client stations sorted by friendly name and station ID.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"station_id":      schema.StringAttribute{Computed: true},
						"friendly_name":   schema.StringAttribute{Computed: true},
						"ip_address":      schema.StringAttribute{Computed: true},
						"mac_address":     schema.StringAttribute{Computed: true},
						"connected":       schema.BoolAttribute{Computed: true},
						"wireless_band":   schema.StringAttribute{Computed: true},
						"connection_type": schema.StringAttribute{Computed: true},
						"ap_id":           schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *StationsDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *StationsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data stationsDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	gid, err := d.client.ResolveGroupID(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving Google Wifi group", err.Error())
		return
	}
	raw, err := d.client.GetStations(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error listing Google Wifi stations", err.Error())
		return
	}

	nameFilter := strings.ToLower(strings.TrimSpace(data.NameFilter.ValueString()))
	macFilter := strings.ToLower(strings.TrimSpace(data.MacFilter.ValueString()))
	connOnly := data.ConnectedOnly.ValueBool()

	items := make([]stationItemModel, 0, len(raw))
	for _, st := range raw {
		if connOnly && !st.Connected {
			continue
		}
		fname := st.FriendlyName
		if fname == "" {
			fname = st.CuratedOuiName
		}
		if nameFilter != "" && !strings.Contains(strings.ToLower(fname), nameFilter) {
			continue
		}
		if macFilter != "" && !strings.Contains(strings.ToLower(st.MacAddress), macFilter) {
			continue
		}
		items = append(items, stationItemModel{
			StationID:      types.StringValue(st.ID),
			FriendlyName:   types.StringValue(fname),
			IPAddress:      types.StringValue(st.IPAddress),
			MacAddress:     types.StringValue(st.MacAddress),
			Connected:      types.BoolValue(st.Connected),
			WirelessBand:   types.StringValue(st.WirelessBand),
			ConnectionType: types.StringValue(st.ConnectionType),
			AccessPointID:  types.StringValue(st.AccessPointID),
		})
	}

	sort.Slice(items, func(i, j int) bool {
		li := strings.ToLower(items[i].FriendlyName.ValueString())
		lj := strings.ToLower(items[j].FriendlyName.ValueString())
		if li != lj {
			return li < lj
		}
		return items[i].StationID.ValueString() < items[j].StationID.ValueString()
	})

	data.ID = types.StringValue(gid)
	data.Stations = items
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
