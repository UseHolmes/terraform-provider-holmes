variable "productive_api_key" {
  type      = string
  sensitive = true
}

resource "holmes_productive_connection" "this" {
  # Write-only: raise api_key_wo_version to send a new token.
  api_key            = var.productive_api_key
  api_key_wo_version = 1
}
