resource "holmes_productive_project" "shop" {
  product_id       = holmes_product.shop.id
  project_id       = "12345"
  environment_id   = holmes_product.shop.environment_id
  pickup_status_id = "101"
  passed_status_id = "102"
  failed_status_id = "103"
  post_comment     = true

  depends_on = [holmes_productive_connection.this]
}
