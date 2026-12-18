package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*appResource)(nil)
	_ resource.ResourceWithImportState = (*appResource)(nil)
)

type appResource struct{ clientHolder }

func newAppResource() resource.Resource { return &appResource{} }

type appModel struct {
	ID          types.Int64  `tfsdk:"id"`
	ProductID   types.Int64  `tfsdk:"product_id"`
	Key         types.String `tfsdk:"key"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	AppType     types.String `tfsdk:"app_type"`
	IsPrimary   types.Bool   `tfsdk:"is_primary"`
	URLs        types.List   `tfsdk:"urls"`
}

type appURLModel struct {
	EnvironmentID types.Int64  `tfsdk:"environment_id"`
	URL           types.String `tfsdk:"url"`
}

var appURLType = types.ObjectType{AttrTypes: map[string]attr.Type{
	"environment_id": types.Int64Type,
	"url":            types.StringType,
}}

func (m *appModel) fill(ctx context.Context, a *client.App) diag.Diagnostics {
	m.ID = types.Int64Value(a.ID)
	m.ProductID = types.Int64Value(a.ProductID)
	m.Key = types.StringValue(a.Key)
	m.Name = types.StringValue(a.Name)
	m.Description = types.StringPointerValue(a.Description)
	m.AppType = types.StringValue(a.AppType)
	m.IsPrimary = types.BoolValue(a.IsPrimary)
	known := map[int64]types.String{}
	if !m.URLs.IsNull() && !m.URLs.IsUnknown() {
		var previous []appURLModel
		if diags := m.URLs.ElementsAs(ctx, &previous, false); diags.HasError() {
			return diags
		}
		for _, u := range previous {
			known[u.EnvironmentID.ValueInt64()] = u.URL
		}
	}
	urls := make([]appURLModel, 0, len(a.URLs))
	for _, u := range a.URLs {
		knownURL, ok := known[u.EnvironmentID]
		if !ok {
			knownURL = types.StringNull()
		}
		urls = append(urls, appURLModel{EnvironmentID: types.Int64Value(u.EnvironmentID), URL: keepURL(knownURL, u.URL)})
	}
	list, diags := types.ListValueFrom(ctx, appURLType, urls)
	m.URLs = list
	return diags
}

// planURLs answers the configured URLs, or nil when the plan leaves them to the server.
func planURLs(ctx context.Context, list types.List) ([]client.AppURL, diag.Diagnostics) {
	if list.IsNull() || list.IsUnknown() {
		return nil, nil
	}
	var models []appURLModel
	diags := list.ElementsAs(ctx, &models, false)
	urls := make([]client.AppURL, 0, len(models))
	for _, m := range models {
		urls = append(urls, client.AppURL{EnvironmentID: m.EnvironmentID.ValueInt64(), URL: m.URL.ValueString()})
	}
	return urls, diags
}

func (r *appResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (r *appResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An app of a product, such as the website or the admin, named in tests as `@key`. A product's primary app comes with the product: see `holmes_product.app_id`.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute(),
			"product_id": parentIDAttribute("Id of the product."),
			"key": schema.StringAttribute{
				MarkdownDescription: "Key tests use, as in `@web`. Changing it replaces the resource.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name":        schema.StringAttribute{MarkdownDescription: "App name.", Required: true},
			"description": schema.StringAttribute{MarkdownDescription: "What the app is for.", Optional: true},
			"app_type": schema.StringAttribute{
				MarkdownDescription: "Kind of app, such as `web`. Holmes picks one when left out.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"is_primary": schema.BoolAttribute{
				MarkdownDescription: "Whether this is the product's primary app.",
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"urls": schema.ListNestedAttribute{
				MarkdownDescription: "Where the app lives in each environment, as a list of `{ environment_id, url }`. It is the complete set: an environment left out loses its URL. Left out entirely, Holmes keeps the URLs it has.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.List{listplanmodifier.UseStateForUnknown()},
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"environment_id": schema.Int64Attribute{MarkdownDescription: "Id of the environment.", Required: true},
					"url":            schema.StringAttribute{MarkdownDescription: "App URL in that environment.", Required: true},
				}},
			},
		},
	}
}

func (r *appResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan appModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	urls, diags := planURLs(ctx, plan.URLs)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateApp(ctx, plan.ProductID.ValueInt64(), client.AppCreate{
		Key:         plan.Key.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: optionalString(plan.Description),
		AppType:     optionalString(plan.AppType),
		URLs:        urls,
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create app", err)
		return
	}
	resp.Diagnostics.Append(plan.fill(ctx, created)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *appResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state appModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Apps().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "app")
		return
	}
	resp.Diagnostics.Append(state.fill(ctx, found)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *appResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state appModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeString(fields, "name", plan.Name, state.Name)
	changeString(fields, "description", plan.Description, state.Description)
	changeString(fields, "app_type", plan.AppType, state.AppType)
	if !plan.URLs.IsUnknown() && !plan.URLs.IsNull() && !plan.URLs.Equal(state.URLs) {
		urls, diags := planURLs(ctx, plan.URLs)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		fields["urls"] = urls
	}
	updated, err := r.client.Apps().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update app", err)
		return
	}
	resp.Diagnostics.Append(plan.fill(ctx, updated)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *appResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state appModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Apps().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete app", err)
	}
}
