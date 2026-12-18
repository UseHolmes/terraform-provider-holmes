variable "name" {
  description = "Product name in Holmes."
  type        = string
}

variable "url" {
  description = "URL of the product's first environment, such as staging."
  type        = string
}

variable "test_username" {
  description = "Username of the test account Holmes signs in with."
  type        = string
}

variable "test_password" {
  description = "Password of the test account. Write-only: it never lands in Terraform state."
  type        = string
  sensitive   = true
}

variable "test_password_version" {
  description = "Raise this number to send a changed password to Holmes."
  type        = number
  default     = 1
}

variable "off_limits" {
  description = "Pinned note every Holmes agent reads."
  type        = string
  default     = "Never place a real order and never e-mail real customers."
}
