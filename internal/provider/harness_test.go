package provider

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

// These helpers drive a resource the way Terraform's plugin server does:
// plan, config and prior state in, new state out, against the fake API.

const (
	testClientID     = "hlmc_test"
	testClientSecret = "hlms_very_secret"
)

type harness struct {
	t        *testing.T
	ctx      context.Context
	fake     *fakeapi.Server
	client   *client.Client
	resource resource.Resource
	schema   schema.Schema
}

func newHarness(t *testing.T, newResource func() resource.Resource) *harness {
	t.Helper()
	fake := fakeapi.New(testClientID, testClientSecret)
	t.Cleanup(fake.Close)
	apiClient, err := client.New(fake.URL, testClientID, testClientSecret, "test", &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return newHarnessWith(t, fake, apiClient, newResource)
}

// newHarnessWith shares a fake and client, for resources that need a parent.
func newHarnessWith(t *testing.T, fake *fakeapi.Server, apiClient *client.Client, newResource func() resource.Resource) *harness {
	t.Helper()
	ctx := context.Background()
	r := newResource()
	var configureResp resource.ConfigureResponse
	r.(resource.ResourceWithConfigure).Configure(ctx, resource.ConfigureRequest{ProviderData: apiClient}, &configureResp)
	if configureResp.Diagnostics.HasError() {
		t.Fatalf("configure: %v", configureResp.Diagnostics)
	}
	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)
	if schemaResp.Diagnostics.HasError() {
		t.Fatalf("schema: %v", schemaResp.Diagnostics)
	}
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("schema is not valid: %v", diags)
	}
	return &harness{t: t, ctx: ctx, fake: fake, client: apiClient, resource: r, schema: schemaResp.Schema}
}

func (h *harness) emptyState() tfsdk.State {
	return tfsdk.State{Schema: h.schema, Raw: tftypes.NewValue(h.schema.Type().TerraformType(h.ctx), nil)}
}

// state turns a model struct into a state value.
func (h *harness) state(model any) tfsdk.State {
	h.t.Helper()
	state := h.emptyState()
	if diags := state.Set(h.ctx, model); diags.HasError() {
		h.t.Fatalf("set state: %v", diags)
	}
	return state
}

func (h *harness) plan(model any) tfsdk.Plan {
	s := h.state(model)
	return tfsdk.Plan{Schema: s.Schema, Raw: s.Raw}
}

func (h *harness) config(model any) tfsdk.Config {
	s := h.state(model)
	return tfsdk.Config{Schema: s.Schema, Raw: s.Raw}
}

// create runs Create with the planned model and the config model (which holds write-only values).
func (h *harness) create(plan any, config any) tfsdk.State {
	h.t.Helper()
	state, diags := h.tryCreate(plan, config)
	if diags.HasError() {
		h.t.Fatalf("create: %v", diags)
	}
	return state
}

func (h *harness) tryCreate(plan any, config any) (tfsdk.State, diag.Diagnostics) {
	h.t.Helper()
	resp := resource.CreateResponse{State: h.emptyState()}
	h.resource.Create(h.ctx, resource.CreateRequest{Plan: h.plan(plan), Config: h.config(config)}, &resp)
	return resp.State, resp.Diagnostics
}

// assertRefused checks that diags hold one API error with this HTTP status and detail.
func assertRefused(t *testing.T, diags diag.Diagnostics, status string, detail string) {
	t.Helper()
	if !diags.HasError() {
		t.Fatalf("succeeded, want HTTP %s: %s", status, detail)
	}
	got := diags.Errors()[0]
	if !strings.Contains(got.Summary(), "HTTP "+status) || got.Detail() != detail {
		t.Fatalf("diagnostic = %q: %q, want HTTP %s: %q", got.Summary(), got.Detail(), status, detail)
	}
}

// read runs Read and answers the new state, null when the resource is gone.
func (h *harness) read(prior tfsdk.State) tfsdk.State {
	h.t.Helper()
	resp := resource.ReadResponse{State: prior}
	h.resource.Read(h.ctx, resource.ReadRequest{State: prior}, &resp)
	if resp.Diagnostics.HasError() {
		h.t.Fatalf("read: %v", resp.Diagnostics)
	}
	return resp.State
}

func (h *harness) update(prior tfsdk.State, plan any, config any) tfsdk.State {
	h.t.Helper()
	resp := resource.UpdateResponse{State: prior}
	h.resource.Update(h.ctx, resource.UpdateRequest{State: prior, Plan: h.plan(plan), Config: h.config(config)}, &resp)
	if resp.Diagnostics.HasError() {
		h.t.Fatalf("update: %v", resp.Diagnostics)
	}
	return resp.State
}

func (h *harness) delete(prior tfsdk.State) {
	h.t.Helper()
	if diags := h.tryDelete(prior); diags.HasError() {
		h.t.Fatalf("delete: %v", diags)
	}
}

func (h *harness) tryDelete(prior tfsdk.State) diag.Diagnostics {
	resp := resource.DeleteResponse{State: prior}
	h.resource.Delete(h.ctx, resource.DeleteRequest{State: prior}, &resp)
	return resp.Diagnostics
}

func (h *harness) importID(id string) (tfsdk.State, bool) {
	resp := resource.ImportStateResponse{State: h.emptyState()}
	h.resource.(resource.ResourceWithImportState).ImportState(h.ctx, resource.ImportStateRequest{ID: id}, &resp)
	return resp.State, !resp.Diagnostics.HasError()
}

func (h *harness) get(state tfsdk.State, model any) {
	h.t.Helper()
	if diags := state.Get(h.ctx, model); diags.HasError() {
		h.t.Fatalf("get state: %v", diags)
	}
}

// lastBody answers the body of the last request with this method.
func (h *harness) lastBody(method string) map[string]any {
	h.t.Helper()
	requests := h.fake.Requests()
	for i := len(requests) - 1; i >= 0; i-- {
		if requests[i].Method == method {
			return requests[i].Body
		}
	}
	h.t.Fatalf("no %s request", method)
	return nil
}

// assertGoneAfterRemoval removes the item in the fake, then checks that Read drops it from state.
func (h *harness) assertGoneAfterRemoval(kind string, id int64, state tfsdk.State) {
	h.t.Helper()
	h.fake.Remove(kind, id)
	if after := h.read(state); !after.Raw.IsNull() {
		h.t.Fatalf("read after a 404 kept the resource in state: %v", after.Raw)
	}
}

func assertKeys(t *testing.T, body map[string]any, want ...string) {
	t.Helper()
	if len(body) != len(want) {
		t.Fatalf("PATCH body = %v, want only %v", body, want)
	}
	for _, key := range want {
		if _, ok := body[key]; !ok {
			t.Fatalf("PATCH body = %v, want only %v", body, want)
		}
	}
}

// makeProduct creates a product directly through the API, for child resources.
func makeProduct(t *testing.T, h *harness) *client.Product {
	t.Helper()
	product, err := h.client.CreateProduct(h.ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	return product
}
