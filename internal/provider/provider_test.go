package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

func configure(t *testing.T, model providerModel) provider.ConfigureResponse {
	t.Helper()
	ctx := context.Background()
	p := New("test")()
	var schemaResp provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &schemaResp)
	state := tfsdk.State{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil)}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Fatal(diags)
	}
	var resp provider.ConfigureResponse
	p.Configure(ctx, provider.ConfigureRequest{Config: tfsdk.Config{Schema: state.Schema, Raw: state.Raw}}, &resp)
	return resp
}

func emptyProviderConfig() providerModel {
	return providerModel{ClientID: types.StringNull(), ClientSecret: types.StringNull(), BaseURL: types.StringNull()}
}

func clearEnv(t *testing.T) {
	t.Setenv(clientIDEnv, "")
	t.Setenv(clientSecretEnv, "")
	t.Setenv(baseURLEnv, "")
}

func TestConfigureMissingCredentials(t *testing.T) {
	clearEnv(t)
	resp := configure(t, emptyProviderConfig())
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error without credentials")
	}
	detail := resp.Diagnostics.Errors()[0].Detail()
	for _, want := range []string{clientIDEnv, clientSecretEnv, "Settings › Organisation › API clients"} {
		if !strings.Contains(detail, want) {
			t.Errorf("diagnostic %q does not name %q", detail, want)
		}
	}
}

func TestConfigureFromEnvironment(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	t.Setenv(clientIDEnv, testClientID)
	t.Setenv(clientSecretEnv, testClientSecret)
	t.Setenv(baseURLEnv, fake.URL)

	resp := configure(t, emptyProviderConfig())
	if resp.Diagnostics.HasError() {
		t.Fatalf("configure: %v", resp.Diagnostics)
	}
	if _, ok := resp.ResourceData.(*client.Client); !ok {
		t.Fatalf("resource data = %T", resp.ResourceData)
	}
	if fake.TokenRequests() != 1 {
		t.Fatalf("configure made %d token requests, want 1", fake.TokenRequests())
	}
}

func TestConfigureBadCredentials(t *testing.T) {
	clearEnv(t)
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	resp := configure(t, providerModel{
		ClientID: types.StringValue(testClientID), ClientSecret: types.StringValue("wrong-secret"), BaseURL: types.StringValue(fake.URL),
	})
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a wrong secret")
	}
	diagnostic := resp.Diagnostics.Errors()[0]
	if diagnostic.Summary() != "Holmes sign-in failed" || !strings.Contains(diagnostic.Detail(), "invalid_client") {
		t.Fatalf("diagnostic = %s: %s", diagnostic.Summary(), diagnostic.Detail())
	}
	if strings.Contains(diagnostic.Detail(), "wrong-secret") {
		t.Fatal("diagnostic repeats the secret")
	}
}

func TestProviderSchemaMarksSecretSensitive(t *testing.T) {
	var resp provider.SchemaResponse
	New("test")().Schema(context.Background(), provider.SchemaRequest{}, &resp)
	if !resp.Schema.Attributes["client_secret"].IsSensitive() {
		t.Fatal("client_secret is not sensitive")
	}
}

// The plugin server Terraform talks to must serve every schema without
// diagnostics. This stands in for `terraform validate` when Terraform is missing.
func TestProtocolServesSchemas(t *testing.T) {
	ctx := context.Background()
	server := providerserver.NewProtocol6(New("test")())()
	resp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range resp.Diagnostics {
		t.Errorf("schema diagnostic: %s: %s", d.Summary, d.Detail)
	}
	for name := range allResources {
		if _, ok := resp.ResourceSchemas["holmes_"+name]; !ok {
			t.Errorf("holmes_%s is not served", name)
		}
	}
	writeOnly := map[string]string{"holmes_test_account": "password", "holmes_productive_connection": "api_key"}
	for resourceName, secret := range writeOnly {
		for _, attribute := range resp.ResourceSchemas[resourceName].Block.Attributes {
			if attribute.Name == secret && !(attribute.WriteOnly && attribute.Sensitive) {
				t.Errorf("%s.%s is not write-only and sensitive: %+v", resourceName, secret, attribute)
			}
		}
	}
}
