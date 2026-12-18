package client

import "fmt"

// Previews is where Holmes tests a product's pull requests before merge, and
// the bypass secret for protected Vercel previews.
type Previews struct {
	ProductID      int64    `json:"product_id"`
	URLPatterns    []string `json:"url_patterns"`
	UseDeployments bool     `json:"use_deployments"`
	// VercelBypass is true when the product's primary app has a bypass secret.
	VercelBypass       bool    `json:"vercel_bypass"`
	VercelBypassSecret *string `json:"vercel_bypass_secret"` // null when VercelBypass is false
}

// PreviewsPut is the body of PUT /v1/products/{product_id}/previews. A
// left-out vercel_bypass leaves the secret as it is; false never removes one.
type PreviewsPut struct {
	URLPatterns    []string `json:"url_patterns"`
	UseDeployments bool     `json:"use_deployments"`
	VercelBypass   *bool    `json:"vercel_bypass,omitempty"`
}

// Previews is the product's previews setting. Every product has one, so Get
// answers not found only for a missing product, and Delete resets it to Holmes's defaults.
func (c *Client) Previews(productID int64) Singleton[Previews] {
	return Singleton[Previews]{c, fmt.Sprintf("/v1/products/%d/previews", productID)}
}
