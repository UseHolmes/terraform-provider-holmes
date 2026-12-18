terraform {
  # Test account passwords and the Productive API token are write-only attributes.
  required_version = ">= 1.11"

  required_providers {
    holmes = {
      source  = "useholmes/holmes"
      version = "~> 0.1"
    }
  }
}

# The secret comes from the HOLMES_CLIENT_SECRET environment variable.
provider "holmes" {
  client_id = "your-client-id"
}
