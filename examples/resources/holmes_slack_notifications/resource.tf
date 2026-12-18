# Connect Slack once for your organisation in Holmes, and invite the Holmes app to the channel.
resource "holmes_slack_notifications" "shop" {
  product_id          = holmes_product.shop.id
  channel_id          = "C0123456789"
  notify_run_failed   = true
  notify_issues_found = true
}
