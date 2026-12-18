package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*productResource)(nil)
	_ resource.ResourceWithImportState = (*productResource)(nil)
)

type productResource struct{ clientHolder }

func newProductResource() resource.Resource { return &productResource{} }

type productModel struct {
	ID            types.Int64  `tfsdk:"id"`
	Name          types.String `tfsdk:"name"`
	URL           types.String `tfsdk:"url"`
	EnvironmentID types.Int64  `tfsdk:"environment_id"`
	AppID         types.Int64  `tfsdk:"app_id"`
}

func (m *productModel) fill(p *client.Product) {
	m.ID = types.Int64Value(p.ID)
	m.Name = types.StringValue(p.Name)
	m.URL = keepURL(m.URL, p.URL)
	m.EnvironmentID = types.Int64PointerValue(p.EnvironmentID)
	m.AppID = types.Int64PointerValue(p.AppID)
}

func (r *productResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_product"
}

func (r *productResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.Int64{int64planmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "A product: a web product Holmes tests. Creating one also creates its first environment and primary app.",
		Attributes: map[string]schema.Attribute{
			"id":             idAttribute(),
			"name":           schema.StringAttribute{MarkdownDescription: "Product name.", Required: true},
			"url":            schema.StringAttribute{MarkdownDescription: "Product URL. On create it is also the first environment's URL.", Required: true},
			"environment_id": schema.Int64Attribute{MarkdownDescription: "Id of the product's first environment. Holmes can change it, or leave it null when the product has none.", Computed: true, PlanModifiers: keep},
			"app_id":         schema.Int64Attribute{MarkdownDescription: "Id of the primary app. Holmes can change it, or leave it null when the product has none.", Computed: true, PlanModifiers: keep},
		},
	}
}

func (r *productResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan productModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateProduct(ctx, client.ProductCreate{Name: plan.Name.ValueString(), URL: plan.URL.ValueString()})
	if err != nil {
		apiError(&resp.Diagnostics, "create product", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state productModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Products().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "product")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *productResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state productModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeString(fields, "name", plan.Name, state.Name)
	changeString(fields, "url", plan.URL, state.URL)
	updated, err := r.client.Products().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update product", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state productModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Products().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete product", err)
	}
}
