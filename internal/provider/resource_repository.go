package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*repositoryResource)(nil)
	_ resource.ResourceWithImportState = (*repositoryResource)(nil)
)

type repositoryResource struct{ clientHolder }

func newRepositoryResource() resource.Resource { return &repositoryResource{} }

type repositoryModel struct {
	ID                  types.String `tfsdk:"id"`
	ProductID           types.Int64  `tfsdk:"product_id"`
	RepoID              types.String `tfsdk:"repo_id"`
	FullName            types.String `tfsdk:"full_name"`
	TestPullRequests    types.Bool   `tfsdk:"test_pull_requests"`
	EnvironmentID       types.Int64  `tfsdk:"environment_id"`
	TargetBranchPattern types.String `tfsdk:"target_branch_pattern"`
	PostPRCheck         types.Bool   `tfsdk:"post_pr_check"`
}

// fill copies what the API answers. GitHub names are case-insensitive, so the
// configured spelling of full_name stays when it names the same repository.
func (m *repositoryModel) fill(r *client.Repository) {
	m.ID = types.StringValue(fmt.Sprintf("%d/%s", r.ProductID, r.ID))
	m.ProductID = types.Int64Value(r.ProductID)
	m.RepoID = types.StringValue(r.ID)
	if m.FullName.IsNull() || m.FullName.IsUnknown() || !strings.EqualFold(m.FullName.ValueString(), r.FullName) {
		m.FullName = types.StringValue(r.FullName)
	}
	m.TestPullRequests = types.BoolValue(r.TestPullRequests)
	m.EnvironmentID = types.Int64PointerValue(r.EnvironmentID)
	m.TargetBranchPattern = types.StringValue(r.TargetBranchPattern)
	m.PostPRCheck = types.BoolValue(r.PostPRCheck)
}

func (r *repositoryResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_repository"
}

func (r *repositoryResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A GitHub repository linked to a product, and how Holmes tests its pull requests. " +
			"The Holmes GitHub app must be installed for your organisation first, in Holmes under **Settings › Integrations › GitHub**.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "`<product_id>/<repo_id>`, the id to import with.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"product_id": parentIDAttribute("Id of the product."),
			"repo_id": schema.StringAttribute{
				MarkdownDescription: "GitHub's numeric id of the repository.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"full_name": schema.StringAttribute{
				MarkdownDescription: "Repository as `owner/name`. The Holmes GitHub app must have access to it. Changing it replaces the resource.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"test_pull_requests": schema.BoolAttribute{
				MarkdownDescription: "Whether Holmes tests this repository's pull requests. Needs `environment_id`. Default `false`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
			},
			"environment_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the environment Holmes tests pull requests on. Needed when `test_pull_requests` is on.",
				Optional:            true,
			},
			"target_branch_pattern": schema.StringAttribute{
				MarkdownDescription: "Only pull requests into branches that match are tested, such as `main` or `release/*`. Empty, the default, means every branch.",
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
			},
			"post_pr_check": schema.BoolAttribute{
				MarkdownDescription: "Whether Holmes posts its result as a check on the pull request. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
		},
	}
}

func (r *repositoryResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan repositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateRepository(ctx, plan.ProductID.ValueInt64(), client.RepositoryCreate{
		FullName:            plan.FullName.ValueString(),
		TestPullRequests:    optionalBool(plan.TestPullRequests),
		EnvironmentID:       plan.EnvironmentID.ValueInt64Pointer(),
		TargetBranchPattern: optionalString(plan.TargetBranchPattern),
		PostPRCheck:         optionalBool(plan.PostPRCheck),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "link repository", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *repositoryResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state repositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.GetRepository(ctx, state.ProductID.ValueInt64(), state.RepoID.ValueString())
	if err != nil {
		readGone(ctx, err, resp, "repository")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *repositoryResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state repositoryModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeBool(fields, "test_pull_requests", plan.TestPullRequests, state.TestPullRequests)
	changeInt64(fields, "environment_id", plan.EnvironmentID, state.EnvironmentID)
	changeString(fields, "target_branch_pattern", plan.TargetBranchPattern, state.TargetBranchPattern)
	changeBool(fields, "post_pr_check", plan.PostPRCheck, state.PostPRCheck)
	updated, err := r.client.UpdateRepository(ctx, state.ProductID.ValueInt64(), state.RepoID.ValueString(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update repository", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *repositoryResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state repositoryModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	err := r.client.DeleteRepository(ctx, state.ProductID.ValueInt64(), state.RepoID.ValueString())
	if err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "unlink repository", err)
	}
}

// ImportState takes "<product_id>/<repo_id>", as in `terraform import holmes_repository.x 1/123456`.
func (r *repositoryResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	productPart, repoID, found := strings.Cut(req.ID, "/")
	productID, err := strconv.ParseInt(productPart, 10, 64)
	if !found || err != nil || repoID == "" {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("expected <product_id>/<repo_id>, such as 1/123456, got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("product_id"), productID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("repo_id"), repoID)...)
}
