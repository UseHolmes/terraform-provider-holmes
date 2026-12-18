package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

func plannedSlack(productID int64, channelID string) slackNotificationsModel {
	return slackNotificationsModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(productID), ChannelID: types.StringValue(channelID),
		ChannelName: types.StringUnknown(), NotifyRunStarted: types.BoolUnknown(), NotifyRunComplete: types.BoolUnknown(),
		NotifyRunFailed: types.BoolUnknown(), NotifyIssuesFound: types.BoolValue(true), NotifyTestsPendingReview: types.BoolUnknown(),
	}
}

func TestSlackNotificationsLifecycle(t *testing.T) {
	h := newHarness(t, newSlackNotificationsResource)
	product := makeProduct(t, h)
	h.fake.ConnectSlack(fakeapi.SlackChannel{ID: "C1", Name: "qa", Member: true})

	planned := plannedSlack(product.ID, "C1")
	state := h.create(planned, planned)
	assertKeys(t, h.lastBody("PUT"), "channel_id", "notify_issues_found")
	var created slackNotificationsModel
	h.get(state, &created)
	// Left-out notify_* take Holmes's defaults; the one set stays.
	if created.ID.ValueInt64() != product.ID || created.ChannelName.ValueString() != "qa" ||
		created.NotifyRunStarted.ValueBool() || !created.NotifyRunComplete.ValueBool() || !created.NotifyRunFailed.ValueBool() ||
		!created.NotifyIssuesFound.ValueBool() || created.NotifyTestsPendingReview.ValueBool() {
		t.Fatalf("created = %+v", created)
	}

	h.fake.ResetRequests()
	louder := created
	louder.NotifyRunStarted = types.BoolValue(true)
	state = h.update(state, louder, louder)
	if body := h.lastBody("PUT"); body["notify_run_started"] != true || body["notify_run_complete"] != true || len(body) != 6 {
		t.Fatalf("PUT body = %v, want the whole setting", body)
	}

	var read slackNotificationsModel
	h.get(h.read(state), &read)
	if read != louder {
		t.Fatalf("read = %+v, want %+v", read, louder)
	}

	// Destroy turns posts off; Holmes keeps the setting, but reads it as gone.
	h.delete(state)
	if h.fake.Slack(product.ID)["enabled"] != false {
		t.Fatal("delete did not turn Slack off")
	}
	if after := h.read(state); !after.Raw.IsNull() {
		t.Fatalf("read of a disabled setting kept it in state: %v", after.Raw)
	}
}

func TestSlackNotificationsRefusals(t *testing.T) {
	h := newHarness(t, newSlackNotificationsResource)
	product := makeProduct(t, h)

	planned := plannedSlack(product.ID, "C1")
	_, diags := h.tryCreate(planned, planned)
	assertRefused(t, diags, "409", "Connect Slack in Holmes first: Settings › Integrations")

	h.fake.ConnectSlack(fakeapi.SlackChannel{ID: "C1", Name: "qa", Member: false})
	_, diags = h.tryCreate(planned, planned)
	assertRefused(t, diags, "422", "Invite the Holmes app to #qa first")

	missing := plannedSlack(product.ID, "C9")
	_, diags = h.tryCreate(missing, missing)
	assertRefused(t, diags, "422", "No Slack channel C9")
}
