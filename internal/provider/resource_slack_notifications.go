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
	_ resource.ResourceWithConfigure   = (*slackNotificationsResource)(nil)
	_ resource.ResourceWithImportState = (*slackNotificationsResource)(nil)
)

type slackNotificationsResource struct{ clientHolder }

func newSlackNotificationsResource() resource.Resource { return &slackNotificationsResource{} }

type slackNotificationsModel struct {
	ID                       types.Int64  `tfsdk:"id"`
	ProductID                types.Int64  `tfsdk:"product_id"`
	ChannelID                types.String `tfsdk:"channel_id"`
	ChannelName              types.String `tfsdk:"channel_name"`
	NotifyRunStarted         types.Bool   `tfsdk:"notify_run_started"`
	NotifyRunComplete        types.Bool   `tfsdk:"notify_run_complete"`
	NotifyRunFailed          types.Bool   `tfsdk:"notify_run_failed"`
	NotifyIssuesFound        types.Bool   `tfsdk:"notify_issues_found"`
	NotifyTestsPendingReview types.Bool   `tfsdk:"notify_tests_pending_review"`
}

func (m *slackNotificationsModel) fill(s *client.SlackNotifications) {
	m.ID = types.Int64Value(s.ProductID)
	m.ProductID = types.Int64Value(s.ProductID)
	m.ChannelID = types.StringValue(s.ChannelID)
	m.ChannelName = types.StringValue(s.ChannelName)
	m.NotifyRunStarted = types.BoolValue(s.NotifyRunStarted)
	m.NotifyRunComplete = types.BoolValue(s.NotifyRunComplete)
	m.NotifyRunFailed = types.BoolValue(s.NotifyRunFailed)
	m.NotifyIssuesFound = types.BoolValue(s.NotifyIssuesFound)
	m.NotifyTestsPendingReview = types.BoolValue(s.NotifyTestsPendingReview)
}

// body is the whole setting. A notify_* Terraform leaves to Holmes is left out, so Holmes's default applies.
func (m *slackNotificationsModel) body() client.SlackNotificationsPut {
	return client.SlackNotificationsPut{
		ChannelID:                m.ChannelID.ValueString(),
		NotifyRunStarted:         optionalBool(m.NotifyRunStarted),
		NotifyRunComplete:        optionalBool(m.NotifyRunComplete),
		NotifyRunFailed:          optionalBool(m.NotifyRunFailed),
		NotifyIssuesFound:        optionalBool(m.NotifyIssuesFound),
		NotifyTestsPendingReview: optionalBool(m.NotifyTestsPendingReview),
	}
}

func (r *slackNotificationsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_slack_notifications"
}

func notifyAttribute(description string) schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: description + " Left out, Holmes keeps the value it has.",
		Optional:            true,
		Computed:            true,
		PlanModifiers:       []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
	}
}

func (r *slackNotificationsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The Slack channel a product posts to, and when. Connect Slack once for your organisation in Holmes under **Settings › Integrations › Slack** " +
			"and invite the Holmes app to the channel. Destroying it turns the product's Slack posts off.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute(),
			"product_id": parentIDAttribute("Id of the product. It is also this resource's id."),
			"channel_id": schema.StringAttribute{
				MarkdownDescription: "Slack channel id, such as `C0123456789`.",
				Required:            true,
			},
			"channel_name": schema.StringAttribute{
				MarkdownDescription: "Name of the channel, as Slack has it.",
				Computed:            true,
			},
			"notify_run_started":          notifyAttribute("Post when a run starts."),
			"notify_run_complete":         notifyAttribute("Post when a run completes."),
			"notify_run_failed":           notifyAttribute("Post when a run fails."),
			"notify_issues_found":         notifyAttribute("Post when Holmes finds issues."),
			"notify_tests_pending_review": notifyAttribute("Post when tests wait for review."),
		},
	}
}

func (r *slackNotificationsResource) put(ctx context.Context, plan *slackNotificationsModel) error {
	saved, err := r.client.SlackNotifications(plan.ProductID.ValueInt64()).Put(ctx, plan.body())
	if err != nil {
		return err
	}
	plan.fill(saved)
	return nil
}

func (r *slackNotificationsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan slackNotificationsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &plan); err != nil {
		apiError(&resp.Diagnostics, "set up Slack notifications", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *slackNotificationsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state slackNotificationsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.SlackNotifications(state.ProductID.ValueInt64()).Get(ctx)
	if err != nil {
		readGone(ctx, err, resp, "Slack notifications")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *slackNotificationsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan slackNotificationsModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &plan); err != nil {
		apiError(&resp.Diagnostics, "update Slack notifications", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *slackNotificationsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state slackNotificationsModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.SlackNotifications(state.ProductID.ValueInt64()).Delete(ctx); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "turn off Slack notifications", err)
	}
}

// ImportState takes the product id, as in `terraform import holmes_slack_notifications.x 1`.
func (r *slackNotificationsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProductSetting(ctx, req, resp)
}
