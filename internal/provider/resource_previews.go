package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*previewsResource)(nil)
	_ resource.ResourceWithImportState = (*previewsResource)(nil)
)

type previewsResource struct{ clientHolder }

func newPreviewsResource() resource.Resource { return &previewsResource{} }

type previewsModel struct {
	ID                 types.Int64  `tfsdk:"id"`
	ProductID          types.Int64  `tfsdk:"product_id"`
	URLPatterns        types.List   `tfsdk:"url_patterns"`
	UseDeployments     types.Bool   `tfsdk:"use_deployments"`
	VercelBypass       types.Bool   `tfsdk:"vercel_bypass"`
	VercelBypassSecret types.String `tfsdk:"vercel_bypass_secret"`
}

func (m *previewsModel) fill(ctx context.Context, p *client.Previews) diag.Diagnostics {
	patterns, diags := types.ListValueFrom(ctx, types.StringType, p.URLPatterns)
	m.ID = types.Int64Value(p.ProductID)
	m.ProductID = types.Int64Value(p.ProductID)
	m.URLPatterns = patterns
	m.UseDeployments = types.BoolValue(p.UseDeployments)
	m.VercelBypass = types.BoolValue(p.VercelBypass)
	m.VercelBypassSecret = types.StringPointerValue(p.VercelBypassSecret)
	return diags
}

func (r *previewsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_previews"
}

func (r *previewsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Where Holmes tests a product's pull requests before merge (**Releases › Settings › Previews**), " +
			"and the bypass secret for protected Vercel previews. If Vercel deploys your previews and is connected to your GitHub repository, " +
			"keep `use_deployments` on. Destroying it puts the defaults back and keeps the secret, because Vercel may still hold it.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute(),
			"product_id": parentIDAttribute("Id of the product. It is also this resource's id."),
			"url_patterns": schema.ListAttribute{
				MarkdownDescription: "Preview URLs no deployment reports, such as `https://{pr_number}.preview.example.com`. Each starts with `https://` " +
					"and uses `{ticket}`, `{pr_number}`, `{branch_slug}` or `{head_sha}`. Empty by default.",
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
			},
			"use_deployments": schema.BoolAttribute{
				MarkdownDescription: "Test a pull request on the URL its GitHub deployment reports, such as a Vercel preview. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
			"vercel_bypass": schema.BoolAttribute{
				MarkdownDescription: "Have Holmes create a protection-bypass secret for protected Vercel previews. " +
					"Holmes never removes a secret: `false` leaves an existing one. Leave it out to only read whether there is one.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"vercel_bypass_secret": schema.StringAttribute{
				MarkdownDescription: "The bypass secret, null while there is none. Sensitive. Paste it in Vercel under " +
					"**Project Settings › Deployment Protection › Protection Bypass for Automation**.",
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseNonNullStateForUnknown()},
			},
		},
	}
}

// put saves the plan. vercel_bypass is sent only when the config sets it, and
// the state then keeps the configured value, as Terraform requires.
func (r *previewsResource) put(ctx context.Context, plan *previewsModel, config tfsdk.Config) diag.Diagnostics {
	var diags diag.Diagnostics
	var configured types.Bool
	diags.Append(config.GetAttribute(ctx, path.Root("vercel_bypass"), &configured)...)
	var patterns []string
	diags.Append(plan.URLPatterns.ElementsAs(ctx, &patterns, false)...)
	if diags.HasError() {
		return diags
	}
	if patterns == nil {
		patterns = []string{}
	}
	saved, err := r.client.Previews(plan.ProductID.ValueInt64()).Put(ctx, client.PreviewsPut{
		URLPatterns: patterns, UseDeployments: plan.UseDeployments.ValueBool(), VercelBypass: optionalBool(configured),
	})
	if err != nil {
		apiError(&diags, "save previews", err)
		return diags
	}
	diags.Append(plan.fill(ctx, saved)...)
	if optionalBool(configured) != nil {
		if !configured.ValueBool() && saved.VercelBypass {
			diags.AddWarning("Holmes keeps the Vercel bypass secret",
				"vercel_bypass = false does not remove an existing secret, so the next plan shows a change. Leave vercel_bypass out instead.")
		}
		plan.VercelBypass = configured
	}
	return diags
}

func (r *previewsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan previewsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.put(ctx, &plan, req.Config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *previewsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state previewsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Previews(state.ProductID.ValueInt64()).Get(ctx)
	if err != nil {
		readGone(ctx, err, resp, "previews")
		return
	}
	resp.Diagnostics.Append(state.fill(ctx, found)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *previewsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan previewsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.put(ctx, &plan, req.Config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *previewsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state previewsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Previews(state.ProductID.ValueInt64()).Delete(ctx); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "reset previews", err)
	}
}

// ImportState takes the product id, as in `terraform import holmes_previews.x 1`.
func (r *previewsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProductSetting(ctx, req, resp)
}
