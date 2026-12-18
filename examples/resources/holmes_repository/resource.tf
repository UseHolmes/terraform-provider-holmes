# Install the Holmes GitHub app for your organisation first, in Holmes.
resource "holmes_repository" "shop" {
  product_id            = holmes_product.shop.id
  full_name             = "example/shop"
  test_pull_requests    = true
  environment_id        = holmes_product.shop.environment_id
  target_branch_pattern = "main"
  post_pr_check         = true
}
