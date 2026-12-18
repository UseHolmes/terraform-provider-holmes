resource "holmes_product" "this" {
  name = var.name
  url  = var.url
}

resource "holmes_persona" "customer" {
  product_id  = holmes_product.this.id
  handle      = "customer"
  name        = "Customer"
  description = "Signs up, orders and pays."
  is_default  = true
}

# One account per environment: this one signs in on the product's first environment.
resource "holmes_test_account" "customer" {
  persona_id          = holmes_persona.customer.id
  environment_id      = holmes_product.this.environment_id
  username            = var.test_username
  password            = var.test_password
  password_wo_version = var.test_password_version
}

resource "holmes_note" "off_limits" {
  product_id = holmes_product.this.id
  title      = "Off limits"
  content    = var.off_limits
  pinned     = true
}
