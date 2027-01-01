// Copyright (c) 2026 Edmond Abraham
// SPDX-License-Identifier: LicenseRef-MITNC-1.0

package provider

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/gitedmond/terraform-provider-gwifi/internal/foyer"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &GwifiProvider{}

// GwifiProvider implements the Terraform Plugin Framework v6 provider for Google Wifi / Nest Wifi.
type GwifiProvider struct {
	version string
}

type GwifiProviderModel struct {
	ConfigPath   types.String `tfsdk:"config_path"`
	Email        types.String `tfsdk:"email"`
	MasterToken  types.String `tfsdk:"master_token"`
	AndroidID    types.String `tfsdk:"android_id"`
	GroupID      types.String `tfsdk:"group_id"`
	APIBaseURL   types.String `tfsdk:"api_base_url"`
	GRPCTarget   types.String `tfsdk:"grpc_target"`
	AuthURL      types.String `tfsdk:"auth_url"`
	InsecureGRPC types.Bool   `tfsdk:"insecure_grpc"`
}

// New returns a provider constructor function for providerserver.Serve and tests.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &GwifiProvider{version: version}
	}
}

func (p *GwifiProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "gwifi"
	resp.Version = p.version
}

func (p *GwifiProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Google Wifi and Nest Wifi routers declaratively via Google Home's private Foyer REST & Proto3 gRPC APIs. Shares credentials seamlessly with `gwifi auth` (`~/.config/gwifi/config.json`) or accepts `GWIFI_*` environment variables.",
		Attributes: map[string]schema.Attribute{
			"config_path": schema.StringAttribute{
				MarkdownDescription: "Path to a `gwifi` config JSON file (default: `~/.config/gwifi/config.json` or `GWIFI_CONFIG_PATH`).",
				Optional:            true,
			},
			"email": schema.StringAttribute{
				MarkdownDescription: "Google account email (overrides config file and `GWIFI_EMAIL`).",
				Optional:            true,
			},
			"master_token": schema.StringAttribute{
				MarkdownDescription: "Google Play Services master token (`aas_et/...`, overrides config file and `GWIFI_MASTER_TOKEN`).",
				Optional:            true,
				Sensitive:           true,
			},
			"android_id": schema.StringAttribute{
				MarkdownDescription: "16-hex-character Android ID paired with `master_token` (overrides config file and `GWIFI_ANDROID_ID`).",
				Optional:            true,
			},
			"group_id": schema.StringAttribute{
				MarkdownDescription: "Google Wifi network group ID. Auto-discovered automatically if your account has a single network.",
				Optional:            true,
			},
			"api_base_url": schema.StringAttribute{
				MarkdownDescription: "Override Foyer REST base URL (for testing/mocking; default `https://googlehomefoyer-pa.googleapis.com/v2`).",
				Optional:            true,
			},
			"grpc_target": schema.StringAttribute{
				MarkdownDescription: "Override Foyer gRPC host:port (for testing/mocking; default `googlehomefoyer-pa.googleapis.com:443`).",
				Optional:            true,
			},
			"auth_url": schema.StringAttribute{
				MarkdownDescription: "Override Google Play Services auth URL (for testing/mocking; default `https://android.clients.google.com/auth`).",
				Optional:            true,
			},
			"insecure_grpc": schema.BoolAttribute{
				MarkdownDescription: "Disable TLS on gRPC calls (strictly for local mock testing).",
				Optional:            true,
			},
		},
	}
}

func (p *GwifiProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var data GwifiProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	explicit := foyer.Credentials{
		Email:       data.Email.ValueString(),
		MasterToken: data.MasterToken.ValueString(),
		AndroidID:   data.AndroidID.ValueString(),
		GroupID:     data.GroupID.ValueString(),
	}
	creds, err := foyer.LoadCredentials(explicit, data.ConfigPath.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to load gwifi credentials", err.Error())
		return
	}

	apiBase := data.APIBaseURL.ValueString()
	if apiBase == "" {
		apiBase = strings.TrimSpace(os.Getenv("GWIFI_API_BASE_URL"))
	}
	grpcTarget := data.GRPCTarget.ValueString()
	if grpcTarget == "" {
		grpcTarget = strings.TrimSpace(os.Getenv("GWIFI_GRPC_TARGET"))
	}
	authURL := data.AuthURL.ValueString()
	if authURL == "" {
		authURL = strings.TrimSpace(os.Getenv("GWIFI_AUTH_URL"))
	}
	insecureGRPC := data.InsecureGRPC.ValueBool()
	if !insecureGRPC && strings.EqualFold(strings.TrimSpace(os.Getenv("GWIFI_INSECURE_GRPC")), "true") {
		insecureGRPC = true
	}

	pollInterval := 2 * time.Second
	if insecureGRPC {
		pollInterval = 10 * time.Millisecond
	}

	client := foyer.NewClient(foyer.ClientConfig{
		Credentials:  creds,
		APIBaseURL:   apiBase,
		GRPCTarget:   grpcTarget,
		AuthURL:      authURL,
		InsecureGRPC: insecureGRPC,
		PollInterval: pollInterval,
	})

	resp.DataSourceData = client
	resp.ResourceData = client
}

func (p *GwifiProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewDNSResource,
		NewStaticIPResource,
		NewPortForwardResource,
		NewNetworkFeaturesResource,
		NewLANResource,
		NewGuestWiFiResource,
		NewPrivacyResource,
		NewStationNameResource,
		NewPreferencesResource,
	}
}

func (p *GwifiProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewGroupDataSource,
		NewStationsDataSource,
	}
}
