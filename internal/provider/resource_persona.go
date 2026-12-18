package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*personaResource)(nil)
	_ resource.ResourceWithImportState = (*personaResource)(nil)
)

type personaResource struct{ clientHolder }

func newPersonaResource() resource.Resource { return &personaResource{} }

type personaModel struct {
	ID          types.Int64  `tfsdk:"id"`
	ProductID   types.Int64  `tfsdk:"product_id"`
	Handle      types.String `tfsdk:"handle"`
	Name        types.String `tfsdk:"name"`
	Description types.String `tfsdk:"description"`
	IsDefault   types.Bool   `tfsdk:"is_default"`
}

func (m *personaModel) fill(p *client.Persona) {
	m.ID = types.Int64Value(p.ID)
	m.ProductID = types.Int64Value(p.ProductID)
	m.Handle = types.StringValue(p.Handle)
	m.Name = types.StringValue(p.Name)
	m.Description = types.StringPointerValue(p.Description)
	m.IsDefault = types.BoolValue(p.IsDefault)
}

func (r *personaResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_persona"
}

func (r *personaResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A persona: a kind of user that tests act as, named in tests as `@handle`.",
		Attributes: map[string]schema.Attribute{
			"id":          idAttribute(),
			"product_id":  parentIDAttribute("Id of the product."),
			"handle":      schema.StringAttribute{MarkdownDescription: "Handle tests use, as in `@customer`.", Required: true},
			"name":        schema.StringAttribute{MarkdownDescription: "Name, such as the role.", Required: true},
			"description": schema.StringAttribute{MarkdownDescription: "One sentence on what this user does.", Optional: true},
			"is_default": schema.BoolAttribute{
				MarkdownDescription: "Whether tests that name no persona use this one. Left out, Holmes keeps the value it has.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *personaResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan personaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreatePersona(ctx, plan.ProductID.ValueInt64(), client.PersonaCreate{
		Handle:      plan.Handle.ValueString(),
		Name:        plan.Name.ValueString(),
		Description: optionalString(plan.Description),
		IsDefault:   optionalBool(plan.IsDefault),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create persona", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *personaResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state personaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Personas().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "persona")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *personaResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state personaModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeString(fields, "handle", plan.Handle, state.Handle)
	changeString(fields, "name", plan.Name, state.Name)
	changeString(fields, "description", plan.Description, state.Description)
	changeBool(fields, "is_default", plan.IsDefault, state.IsDefault)
	updated, err := r.client.Personas().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update persona", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *personaResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state personaModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Personas().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete persona", err)
	}
}
