terraform {
  required_version = ">= 1.11"

  required_providers {
    holmes = {
      source  = "UseHolmes/holmes"
      version = "~> 0.1"
    }
  }
}

variable "holmes_client_id" {
  description = "Holmes API client id (Settings › Organisation › API clients)."
  type        = string
}

variable "holmes_client_secret" {
  description = "Holmes API client secret, shown once when the API client is made."
  type        = string
  sensitive   = true
}

variable "test_password" {
  description = "Password of the staging test account."
  type        = string
  sensitive   = true
}

variable "github_repository" {
  description = "owner/name of the GitHub repository. Install the Holmes GitHub app on it first (Settings › Integrations)."
  type        = string
  default     = "example/shop"
}

variable "slack_channel_id" {
  description = "Slack channel id, such as C0123456789. Connect Slack in Holmes first and invite the Holmes app to the channel."
  type        = string
}

variable "productive_api_key" {
  description = "Productive API token with Read / Write access. Write-only: it never lands in Terraform state."
  type        = string
  sensitive   = true
}

variable "productive_api_key_version" {
  description = "Raise this number to send a changed Productive API token to Holmes."
  type        = number
  default     = 1
}

variable "productive" {
  description = "Productive project Holmes picks tickets up from, and the statuses it moves them through."
  type = object({
    project_id       = string
    pickup_status_id = string
    passed_status_id = string
    failed_status_id = string
  })
}

provider "holmes" {
  client_id     = var.holmes_client_id
  client_secret = var.holmes_client_secret
}

module "shop" {
  source = "./modules/holmes-project"

  name          = "Example shop"
  url           = "https://staging.example.com"
  test_username = "qa@example.com"
  test_password = var.test_password
}

# Test pull requests on the staging environment and post the result as a check on GitHub.
resource "holmes_repository" "shop" {
  product_id         = module.shop.product_id
  full_name          = var.github_repository
  test_pull_requests = true
  environment_id     = module.shop.environment_id
  post_pr_check      = true
}

resource "holmes_slack_notifications" "shop" {
  product_id          = module.shop.product_id
  channel_id          = var.slack_channel_id
  notify_run_failed   = true
  notify_issues_found = true
}

# One Productive connection per organisation.
resource "holmes_productive_connection" "this" {
  api_key            = var.productive_api_key
  api_key_wo_version = var.productive_api_key_version
}

resource "holmes_productive_project" "shop" {
  product_id       = module.shop.product_id
  project_id       = var.productive.project_id
  environment_id   = module.shop.environment_id
  pickup_status_id = var.productive.pickup_status_id
  passed_status_id = var.productive.passed_status_id
  failed_status_id = var.productive.failed_status_id

  depends_on = [holmes_productive_connection.this]
}

# Test pull requests on the preview URL their GitHub deployment reports, such as
# a Vercel preview, and have Holmes make a bypass secret for protected previews.
resource "holmes_previews" "shop" {
  product_id      = module.shop.product_id
  use_deployments = true
  vercel_bypass   = true
}

# Paste it in Vercel: Project Settings › Deployment Protection › Protection Bypass for Automation.
# Read it with `terraform output -raw vercel_bypass_secret`.
output "vercel_bypass_secret" {
  value     = holmes_previews.shop.vercel_bypass_secret
  sensitive = true
}

output "shop_product_id" {
  value = module.shop.product_id
}
