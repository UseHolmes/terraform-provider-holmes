//go:build tools

// Package tools pins the tools the build uses, so `go generate` is reproducible.
package tools

import (
	// Generates the Terraform Registry documentation in docs/.
	_ "github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs"
)
