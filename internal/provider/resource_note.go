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
	_ resource.ResourceWithConfigure   = (*noteResource)(nil)
	_ resource.ResourceWithImportState = (*noteResource)(nil)
)

type noteResource struct{ clientHolder }

func newNoteResource() resource.Resource { return &noteResource{} }

type noteModel struct {
	ID        types.Int64  `tfsdk:"id"`
	ProductID types.Int64  `tfsdk:"product_id"`
	Title     types.String `tfsdk:"title"`
	Content   types.String `tfsdk:"content"`
	Pinned    types.Bool   `tfsdk:"pinned"`
}

func (m *noteModel) fill(n *client.Note) {
	m.ID = types.Int64Value(n.ID)
	m.ProductID = types.Int64Value(n.ProductID)
	m.Title = types.StringValue(n.Title)
	m.Content = types.StringValue(n.Content)
	m.Pinned = types.BoolValue(n.Pinned)
}

func (r *noteResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_note"
}

func (r *noteResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A product note. Every agent reads a pinned note, so use one for rules like what is off limits.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute(),
			"product_id": parentIDAttribute("Id of the product."),
			"title":      schema.StringAttribute{MarkdownDescription: "Note title.", Required: true},
			"content":    schema.StringAttribute{MarkdownDescription: "Note text, in markdown.", Required: true},
			"pinned": schema.BoolAttribute{
				MarkdownDescription: "Whether every agent reads this note. Left out, Holmes keeps the value it has.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *noteResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan noteModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateNote(ctx, plan.ProductID.ValueInt64(), client.NoteCreate{
		Title:   plan.Title.ValueString(),
		Content: plan.Content.ValueString(),
		Pinned:  optionalBool(plan.Pinned),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create note", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *noteResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state noteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Notes().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "note")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *noteResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state noteModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeString(fields, "title", plan.Title, state.Title)
	changeString(fields, "content", plan.Content, state.Content)
	changeBool(fields, "pinned", plan.Pinned, state.Pinned)
	updated, err := r.client.Notes().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update note", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *noteResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state noteModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Notes().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete note", err)
	}
}
