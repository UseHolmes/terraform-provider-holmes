# Terraform provider for Holmes

Describe your Holmes setup in code: products, environments, apps, personas,
test accounts, notes, linked repositories, Slack notifications, Productive and
previews.
Apply it from CI and reuse one module across projects.

Resources: `holmes_product`, `holmes_environment`, `holmes_app`,
`holmes_persona`, `holmes_test_account`, `holmes_note`. Each can be imported
by its Holmes id, as in `terraform import holmes_note.rules 50`.

Integration resources:

| Resource | What it sets | Import id |
| --- | --- | --- |
| `holmes_repository` | A GitHub repository linked to a product, whether Holmes tests its pull requests (on which environment, into which branches) and posts a check on them | `<product_id>/<repo_id>`, such as `1/123456` |
| `holmes_slack_notifications` | The product's Slack channel and which events it posts | the product id |
| `holmes_productive_connection` | The organisation's Productive connection (one per organisation) | `productive` |
| `holmes_productive_project` | The Productive project a product tests tickets from, and the statuses Holmes moves them through | the product id |
| `holmes_previews` | Where Holmes tests a product's pull requests before merge: preview URL patterns, the URL a GitHub deployment reports (such as a Vercel preview), and a Vercel protection bypass secret | the product id |

Connections that sign in through OAuth stay a one-time click in Holmes, per
organisation: install the Holmes GitHub app on the repositories and connect
Slack under **Settings › Integrations** first. Terraform then links products to
them. Productive uses an API token, so its connection can live in Terraform.
Destroying `holmes_slack_notifications` or `holmes_productive_project` turns
them off for the product.
Destroying `holmes_previews` puts its defaults back (no patterns, deployments
on) and keeps the bypass secret.

## Credentials

In Holmes, open **Settings › Organisation › API clients** and make an API
client. Copy the client id and secret: the secret is shown once. The provider
signs in with them (OAuth2 client credentials) and acts as the person who made
the API client, within that organisation.

```hcl
terraform {
  required_providers {
    holmes = {
      source  = "UseHolmes/holmes"
      version = "~> 0.1"
    }
  }
}

provider "holmes" {
  client_id     = var.holmes_client_id
  client_secret = var.holmes_client_secret
}
```

Or leave the block empty and set environment variables, which suits CI:

```hcl
provider "holmes" {}
```

```sh
export HOLMES_CLIENT_ID=...
export HOLMES_CLIENT_SECRET=...
# export HOLMES_BASE_URL=https://api.useholmes.com   # the default
```

## Example

```hcl
resource "holmes_product" "shop" {
  name = "Example shop"
  url  = "https://staging.example.com"
}

resource "holmes_persona" "customer" {
  product_id = holmes_product.shop.id
  handle     = "customer"
  name       = "Customer"
  is_default = true
}

resource "holmes_test_account" "customer" {
  persona_id          = holmes_persona.customer.id
  environment_id      = holmes_product.shop.environment_id
  username            = "qa@example.com"
  password            = var.test_password
  password_wo_version = 1
}

resource "holmes_note" "off_limits" {
  product_id = holmes_product.shop.id
  title      = "Off limits"
  content    = "Never place a real order."
  pinned     = true
}
```

`examples/basic/` has the same setup as a reusable module.

```hcl
resource "holmes_repository" "shop" {
  product_id         = holmes_product.shop.id
  full_name          = "example/shop"
  test_pull_requests = true
  environment_id     = holmes_product.shop.environment_id
  post_pr_check      = true
}

resource "holmes_slack_notifications" "shop" {
  product_id = holmes_product.shop.id
  channel_id = var.slack_channel_id
}

resource "holmes_productive_connection" "this" {
  api_key            = var.productive_api_key
  api_key_wo_version = 1
}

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
```

`vercel_bypass = true` has Holmes make the secret; `vercel_bypass_secret` is
sensitive and stays the same across plans. Holmes never removes a secret, so
`false` leaves an existing one: leave `vercel_bypass` out to only read it.

`password` and `mfa_secret` of a test account and `api_key` of the Productive
connection are write-only (Terraform 1.11 or newer): they are sent to Holmes
but never stored in the state. To send a changed value, raise its
`*_wo_version` number.

## Build and run locally

```sh
go build -o bin/terraform-provider-holmes .
go test ./...
```

Point Terraform at the build in `~/.terraformrc`:

```hcl
provider_installation {
  dev_overrides {
    "UseHolmes/holmes" = "/absolute/path/to/terraform-provider-holmes/bin"
  }
  direct {}
}
```

With dev overrides, skip `terraform init` and run `terraform plan` directly.

## Releasing

Push a tag `vX.Y.Z` on `main`. The Release workflow runs the tests, builds
every platform with GoReleaser, signs the checksums with the key in the `release`
environment's `GPG_PRIVATE_KEY` and `PASSPHRASE` secrets, and publishes a
GitHub release. The job waits until a maintainer other than the one who
pushed the tag approves it.
The Terraform Registry picks the release up on its own.

Regenerate the docs in `docs/` with `go generate ./...` after a schema
change; the Tests workflow fails when they are out of date.
