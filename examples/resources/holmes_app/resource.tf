resource "holmes_app" "admin" {
  product_id  = holmes_product.shop.id
  key         = "admin"
  name        = "Admin"
  description = "Back office where staff manage orders."

  urls = [
    {
      environment_id = holmes_product.shop.environment_id
      url            = "https://admin.staging.example.com"
    },
  ]
}
