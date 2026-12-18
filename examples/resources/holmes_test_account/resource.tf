variable "test_password" {
  type      = string
  sensitive = true
}

resource "holmes_test_account" "customer" {
  persona_id     = holmes_persona.customer.id
  environment_id = holmes_product.shop.environment_id
  username       = "qa@example.com"

  # Write-only: raise password_wo_version to send a new password.
  password            = var.test_password
  password_wo_version = 1
}
