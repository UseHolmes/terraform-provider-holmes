resource "holmes_persona" "customer" {
  product_id  = holmes_product.shop.id
  handle      = "customer"
  name        = "Customer"
  description = "Signs up, orders and pays."
  is_default  = true
}
