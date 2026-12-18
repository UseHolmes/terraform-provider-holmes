resource "holmes_environment" "production" {
  product_id       = holmes_product.shop.id
  name             = "Production"
  base_url         = "https://www.example.com"
  env_type         = "production"
  browser_timezone = "Europe/Brussels"
}
