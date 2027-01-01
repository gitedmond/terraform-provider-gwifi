// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ resource.Resource                = &PortForwardResource{}
	_ resource.ResourceWithConfigure   = &PortForwardResource{}
	_ resource.ResourceWithImportState = &PortForwardResource{}
)

type PortForwardResource struct {
	client *foyer.Client
}

type portForwardResourceModel struct {
	ID           types.String `tfsdk:"id"`
	StationID    types.String `tfsdk:"station_id"`
	IPAddress    types.String `tfsdk:"ip_address"`
	WanStartPort types.Int64  `tfsdk:"wan_start_port"`
	WanEndPort   types.Int64  `tfsdk:"wan_end_port"`
	LanStartPort types.Int64  `tfsdk:"lan_start_port"`
	Protocol     types.String `tfsdk:"protocol"`
	IPv6         types.Bool   `tfsdk:"ipv6"`
}

func NewPortForwardResource() resource.Resource { return &PortForwardResource{} }

func (r *PortForwardResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_port_forward"
}

func (r *PortForwardResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages an IPv4 port forwarding rule (`CreatePortForwarding`) or IPv6 exposed port rule (`CreateExposedPort`) and cleans up via `DeleteExposedPort`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Composite rule ID (`<group_id>/<v4|v6>/<protocol>/<wan_start>-<wan_end>/<lan_start>/<station_id>`).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"station_id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Target station UUID (required for IPv6; auto-resolved from `ip_address` on IPv4 if omitted).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"ip_address": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Target IPv4 address (auto-resolved from `station_id` if omitted on IPv4).",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"wan_start_port": schema.Int64Attribute{
				Required:            true,
				MarkdownDescription: "External WAN start port (1..65535).",
				Validators:          []validator.Int64{int64validator.Between(1, 65535)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"wan_end_port": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "External WAN end port (defaults to `wan_start_port`).",
				Validators:          []validator.Int64{int64validator.Between(1, 65535)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
			},
			"lan_start_port": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Internal LAN start port for IPv4 forwarding (defaults to `wan_start_port`; 0 for IPv6).",
				Validators:          []validator.Int64{int64validator.Between(0, 65535)},
				PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace(), int64planmodifier.UseStateForUnknown()},
			},
			"protocol": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Transport protocol: `tcp`, `udp`, or `both`.",
				Validators:          []validator.String{stringvalidator.OneOf("tcp", "udp", "both")},
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"ipv6": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "If `true`, creates an IPv6 exposed port opening instead of IPv4 NAT forwarding.",
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.RequiresReplace()},
			},
		},
	}
}

func (r *PortForwardResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func makePortForwardID(gid string, ipv6 bool, proto string, ws, we, ls int, sid string) string {
	ver := "v4"
	if ipv6 {
		ver = "v6"
	}
	return fmt.Sprintf("%s/%s/%s/%d-%d/%d/%s", gid, ver, proto, ws, we, ls, sid)
}

func (r *PortForwardResource) resolveStationAndIP(ctx context.Context, sid, ip string, ipv6 bool) (string, string, error) {
	sid = strings.TrimSpace(sid)
	ip = strings.TrimSpace(ip)
	if ipv6 {
		if sid == "" {
			return "", "", fmt.Errorf("station_id is required when ipv6 = true")
		}
		return sid, "", nil
	}

	if ip != "" {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !addr.Is4() {
			return "", "", fmt.Errorf("invalid IPv4 address %q", ip)
		}
		ip = addr.String()
	}

	if sid != "" && ip != "" {
		return sid, ip, nil
	}

	g, err := r.client.GetGroup(ctx)
	if err != nil {
		return "", "", err
	}
	stations, err := r.client.GetStations(ctx)
	if err != nil {
		return "", "", err
	}

	if sid != "" && ip == "" {
		for _, m := range g.NormalizedStaticIPs() {
			if m.StationID == sid && m.IPAddress != "" {
				ip = m.IPAddress
				break
			}
		}
		if ip == "" {
			for _, st := range stations {
				if st.ID == sid && st.IPAddress != "" {
					ip = st.IPAddress
					break
				}
			}
		}
		if ip == "" {
			return "", "", fmt.Errorf("could not resolve IPv4 address for station_id %q; specify ip_address or create a gwifi_static_ip first", sid)
		}
		return sid, ip, nil
	}

	if ip != "" && sid == "" {
		for _, m := range g.NormalizedStaticIPs() {
			if m.IPAddress == ip && m.StationID != "" {
				sid = m.StationID
				break
			}
		}
		if sid == "" {
			for _, st := range stations {
				if st.IPAddress == ip && st.ID != "" {
					sid = st.ID
					break
				}
			}
		}
		return sid, ip, nil
	}

	return "", "", fmt.Errorf("specify at least one of station_id or ip_address")
}

func (r *PortForwardResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan portForwardResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	ipv6 := plan.IPv6.ValueBool()
	ws := int(plan.WanStartPort.ValueInt64())
	we := ws
	if !plan.WanEndPort.IsNull() && !plan.WanEndPort.IsUnknown() {
		we = int(plan.WanEndPort.ValueInt64())
	}
	if ws > we {
		resp.Diagnostics.AddError("Invalid port range", fmt.Sprintf("wan_start_port (%d) cannot exceed wan_end_port (%d)", ws, we))
		return
	}
	ls := 0
	if !ipv6 {
		ls = ws
		if !plan.LanStartPort.IsNull() && !plan.LanStartPort.IsUnknown() && plan.LanStartPort.ValueInt64() > 0 {
			ls = int(plan.LanStartPort.ValueInt64())
		}
	}
	proto := strings.ToLower(plan.Protocol.ValueString())

	sid, ip, err := r.resolveStationAndIP(ctx, plan.StationID.ValueString(), plan.IPAddress.ValueString(), ipv6)
	if err != nil {
		resp.Diagnostics.AddError("Unable to resolve port forward target", err.Error())
		return
	}
	if err := r.client.CreatePortForward(ctx, sid, ip, ws, we, ls, proto, ipv6); err != nil {
		resp.Diagnostics.AddError("Error creating port forward rule", err.Error())
		return
	}

	g, err := r.client.GetGroup(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading back port forward rule", err.Error())
		return
	}
	if sid == "" {
		for _, m := range g.NormalizedPortForwards() {
			if m.IPv6 == ipv6 && m.Protocol == proto && m.WanStartPort == ws && m.WanEndPort == we && (m.IPAddress == ip || ip == "") && m.StationID != "" {
				sid = m.StationID
				break
			}
		}
	}

	plan.StationID = types.StringValue(sid)
	plan.IPAddress = types.StringValue(ip)
	plan.WanEndPort = types.Int64Value(int64(we))
	plan.LanStartPort = types.Int64Value(int64(ls))
	plan.ID = types.StringValue(makePortForwardID(g.ID, ipv6, proto, ws, we, ls, sid))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *PortForwardResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state portForwardResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	g, err := r.client.GetGroup(ctx)
	if err != nil {
		resp.Diagnostics.AddError("Error reading port forward rules", err.Error())
		return
	}

	ipv6 := state.IPv6.ValueBool()
	proto := strings.ToLower(state.Protocol.ValueString())
	ws := int(state.WanStartPort.ValueInt64())
	we := int(state.WanEndPort.ValueInt64())
	if we == 0 {
		we = ws
	}
	sid := state.StationID.ValueString()
	ip := state.IPAddress.ValueString()

	for _, m := range g.NormalizedPortForwards() {
		if m.IPv6 != ipv6 || m.Protocol != proto || m.WanStartPort != ws || m.WanEndPort != we {
			continue
		}
		if sid != "" && m.StationID != "" && m.StationID != sid {
			continue
		}
		if !ipv6 && ip != "" && m.IPAddress != "" && m.IPAddress != ip {
			continue
		}
		if m.StationID != "" {
			state.StationID = types.StringValue(m.StationID)
		}
		if m.IPAddress != "" {
			state.IPAddress = types.StringValue(m.IPAddress)
		} else if ipv6 {
			state.IPAddress = types.StringValue("")
		}
		state.WanStartPort = types.Int64Value(int64(m.WanStartPort))
		state.WanEndPort = types.Int64Value(int64(m.WanEndPort))
		state.LanStartPort = types.Int64Value(int64(m.LanStartPort))
		state.ID = types.StringValue(makePortForwardID(g.ID, ipv6, proto, m.WanStartPort, m.WanEndPort, m.LanStartPort, state.StationID.ValueString()))
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.State.RemoveResource(ctx)
}

func (r *PortForwardResource) Update(_ context.Context, _ resource.UpdateRequest, resp *resource.UpdateResponse) {
	// All mutable attributes have RequiresReplace() — Update is never called.
	resp.Diagnostics.AddError("Unexpected Update", "gwifi_port_forward attributes require replacement")
}

func (r *PortForwardResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state portForwardResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ipv6 := state.IPv6.ValueBool()
	ws := int(state.WanStartPort.ValueInt64())
	we := int(state.WanEndPort.ValueInt64())
	if we == 0 {
		we = ws
	}
	ls := int(state.LanStartPort.ValueInt64())
	proto := strings.ToLower(state.Protocol.ValueString())
	sid := state.StationID.ValueString()
	if sid == "" {
		resolvedSID, _, err := r.resolveStationAndIP(ctx, "", state.IPAddress.ValueString(), ipv6)
		if err == nil {
			sid = resolvedSID
		}
	}
	if sid == "" {
		resp.Diagnostics.AddError("Cannot delete port forward", "station_id is required by DeleteExposedPort and could not be resolved")
		return
	}
	if err := r.client.DeletePortForward(ctx, sid, ws, we, ls, proto, ipv6); err != nil {
		resp.Diagnostics.AddError("Error deleting port forward rule", err.Error())
		return
	}
}

func (r *PortForwardResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// Format: <group_id>/<v4|v6>/<protocol>/<wan_start>-<wan_end>/<lan_start>/<station_id>
	parts := strings.Split(strings.TrimSpace(req.ID), "/")
	if len(parts) != 6 {
		resp.Diagnostics.AddError("Invalid import ID", "Expected '<group_id>/<v4|v6>/<protocol>/<wan_start>-<wan_end>/<lan_start>/<station_id>'")
		return
	}
	ipv6 := strings.EqualFold(parts[1], "v6")
	proto := strings.ToLower(parts[2])
	portRange := strings.Split(parts[3], "-")
	ws, err := strconv.Atoi(portRange[0])
	if err != nil {
		resp.Diagnostics.AddError("Invalid import wan_start_port", err.Error())
		return
	}
	we := ws
	if len(portRange) == 2 {
		we, err = strconv.Atoi(portRange[1])
		if err != nil {
			resp.Diagnostics.AddError("Invalid import wan_end_port", err.Error())
			return
		}
	}
	ls, err := strconv.Atoi(parts[4])
	if err != nil {
		resp.Diagnostics.AddError("Invalid import lan_start_port", err.Error())
		return
	}
	sid := parts[5]

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("ipv6"), ipv6)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("protocol"), proto)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("wan_start_port"), int64(ws))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("wan_end_port"), int64(we))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("lan_start_port"), int64(ls))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("station_id"), sid)...)
}
