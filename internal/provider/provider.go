// Package provider is the Holmes Terraform provider.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

const (
	clientIDEnv     = "HOLMES_CLIENT_ID"
	clientSecretEnv = "HOLMES_CLIENT_SECRET"
	baseURLEnv      = "HOLMES_BASE_URL"
	defaultBaseURL  = "https://api.useholmes.com"
)

var _ provider.Provider = (*holmesProvider)(nil)

type holmesProvider struct {
	version string
}

type providerModel struct {
	ClientID     types.String `tfsdk:"client_id"`
	ClientSecret types.String `tfsdk:"client_secret"`
	BaseURL      types.String `tfsdk:"base_url"`
}

// New answers a constructor for the provider, as providerserver.Serve wants it.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &holmesProvider{version: version}
	}
}

func (p *holmesProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "holmes"
	resp.Version = p.version
}

func (p *holmesProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manage Holmes products, environments, apps, personas, test accounts, pinned notes, linked GitHub repositories, previews, Slack notifications and Productive as code.",
		Attributes: map[string]schema.Attribute{
			"client_id": schema.StringAttribute{
				MarkdownDescription: "The API client's ID, made in Holmes under **Settings › Organisation › API clients**. Defaults to the `" + clientIDEnv + "` environment variable.",
				Optional:            true,
			},
			"client_secret": schema.StringAttribute{
				MarkdownDescription: "The API client's secret, shown once when the API client is made. Sensitive. Defaults to the `" + clientSecretEnv + "` environment variable; keep it out of your configuration.",
				Optional:            true,
				Sensitive:           true,
			},
			"base_url": schema.StringAttribute{
				MarkdownDescription: "The Holmes API. Defaults to the `" + baseURLEnv + "` environment variable, then `" + defaultBaseURL + "`.",
				Optional:            true,
			},
		},
	}
}

func (p *holmesProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if config.ClientID.IsUnknown() || config.ClientSecret.IsUnknown() || config.BaseURL.IsUnknown() {
		resp.Diagnostics.AddError(
			"Holmes provider settings are not known yet",
			"client_id, client_secret and base_url must be known when Terraform plans. Do not set them from a resource that is created in the same run.",
		)
		return
	}

	clientID := firstSet(config.ClientID.ValueString(), os.Getenv(clientIDEnv))
	clientSecret := firstSet(config.ClientSecret.ValueString(), os.Getenv(clientSecretEnv))
	if clientID == "" || clientSecret == "" {
		resp.Diagnostics.AddError(
			"Missing Holmes API client credentials",
			"Set client_id and client_secret in the provider block, or the "+clientIDEnv+" and "+clientSecretEnv+
				" environment variables. Make an API client in Holmes under Settings › Organisation › API clients; its secret is shown once.",
		)
		return
	}
	baseURL := firstSet(config.BaseURL.ValueString(), os.Getenv(baseURLEnv), defaultBaseURL)

	apiClient, err := client.New(baseURL, clientID, clientSecret, "terraform-provider-holmes/"+p.version, client.DefaultHTTPClient())
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("base_url"), "Invalid Holmes provider settings", err.Error())
		return
	}
	if err := apiClient.SignIn(); err != nil {
		resp.Diagnostics.AddError("Holmes sign-in failed", err.Error())
		return
	}
	resp.ResourceData = apiClient
	resp.DataSourceData = apiClient
}

func (p *holmesProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newProductResource,
		newEnvironmentResource,
		newAppResource,
		newPersonaResource,
		newTestAccountResource,
		newNoteResource,
		newRepositoryResource,
		newSlackNotificationsResource,
		newProductiveConnectionResource,
		newProductiveProjectResource,
		newPreviewsResource,
	}
}

func (p *holmesProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

func firstSet(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
