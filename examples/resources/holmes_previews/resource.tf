# Test pull requests on the preview URL their GitHub deployment reports, such as
# a Vercel preview, and have Holmes create a bypass secret for protected previews.
resource "holmes_previews" "shop" {
  product_id      = holmes_product.shop.id
  use_deployments = true
  vercel_bypass   = true
}

# Paste it in Vercel: Project Settings › Deployment Protection › Protection Bypass for Automation.
output "vercel_bypass_secret" {
  value     = holmes_previews.shop.vercel_bypass_secret
  sensitive = true
}
