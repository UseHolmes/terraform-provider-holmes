package client

import (
	"context"
	"fmt"
)

// Product is a product. Creating one also creates its first environment and primary app.
type Product struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	URL           string `json:"url"`
	EnvironmentID *int64 `json:"environment_id"` // null when the product has no environment
	AppID         *int64 `json:"app_id"`         // null when the product has no primary app
}

// ProductCreate is the body of POST /v1/products.
type ProductCreate struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Environment is one environment of a product, such as staging.
type Environment struct {
	ID              int64  `json:"id"`
	ProductID       int64  `json:"product_id"`
	Name            string `json:"name"`
	EnvType         string `json:"env_type"`
	BaseURL         string `json:"base_url"`
	BrowserTimezone string `json:"browser_timezone"`
}

// EnvironmentCreate is the body of POST /v1/products/{product_id}/environments.
type EnvironmentCreate struct {
	Name            string  `json:"name"`
	BaseURL         string  `json:"base_url"`
	EnvType         *string `json:"env_type,omitempty"`
	BrowserTimezone *string `json:"browser_timezone,omitempty"`
}

// AppURL is where an app lives in one environment.
type AppURL struct {
	EnvironmentID int64  `json:"environment_id"`
	URL           string `json:"url"`
}

// App is one app of a product, such as the website or the admin.
type App struct {
	ID          int64    `json:"id"`
	ProductID   int64    `json:"product_id"`
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description *string  `json:"description"`
	AppType     string   `json:"app_type"`
	IsPrimary   bool     `json:"is_primary"`
	URLs        []AppURL `json:"urls"`
}

// AppCreate is the body of POST /v1/products/{product_id}/apps.
type AppCreate struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description *string  `json:"description,omitempty"`
	AppType     *string  `json:"app_type,omitempty"`
	URLs        []AppURL `json:"urls,omitempty"`
}

// Persona is a kind of user that tests act as.
type Persona struct {
	ID          int64   `json:"id"`
	ProductID   int64   `json:"product_id"`
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IsDefault   bool    `json:"is_default"`
}

// PersonaCreate is the body of POST /v1/products/{product_id}/personas.
type PersonaCreate struct {
	Handle      string  `json:"handle"`
	Name        string  `json:"name"`
	Description *string `json:"description,omitempty"`
	IsDefault   *bool   `json:"is_default,omitempty"`
}

// TestAccount is a persona's sign-in on one environment. The API never answers
// the password or the MFA secret, only whether they are set.
type TestAccount struct {
	ID                int64   `json:"id"`
	PersonaID         int64   `json:"persona_id"`
	EnvironmentID     int64   `json:"environment_id"`
	Username          string  `json:"username"`
	LoginMethod       string  `json:"login_method"`
	MFAMethod         *string `json:"mfa_method"`
	LoginInstructions *string `json:"login_instructions"`
	HasPassword       bool    `json:"has_password"`
	HasMFASecret      bool    `json:"has_mfa_secret"`
}

// TestAccountCreate is the body of POST /v1/personas/{persona_id}/accounts.
type TestAccountCreate struct {
	EnvironmentID     int64   `json:"environment_id"`
	Username          string  `json:"username"`
	LoginMethod       *string `json:"login_method,omitempty"`
	MFAMethod         *string `json:"mfa_method,omitempty"`
	LoginInstructions *string `json:"login_instructions,omitempty"`
	Password          *string `json:"password,omitempty"`
	MFASecret         *string `json:"mfa_secret,omitempty"`
}

// Note is a product note. A pinned note is read by every agent.
type Note struct {
	ID        int64  `json:"id"`
	ProductID int64  `json:"product_id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Pinned    bool   `json:"pinned"`
}

// NoteCreate is the body of POST /v1/products/{product_id}/notes.
type NoteCreate struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Pinned  *bool  `json:"pinned,omitempty"`
}

func (c *Client) Products() Service[Product] { return Service[Product]{c, "/v1/products"} }
func (c *Client) Environments() Service[Environment] {
	return Service[Environment]{c, "/v1/environments"}
}
func (c *Client) Apps() Service[App]                 { return Service[App]{c, "/v1/apps"} }
func (c *Client) Personas() Service[Persona]         { return Service[Persona]{c, "/v1/personas"} }
func (c *Client) TestAccounts() Service[TestAccount] { return Service[TestAccount]{c, "/v1/accounts"} }
func (c *Client) Notes() Service[Note]               { return Service[Note]{c, "/v1/notes"} }

// CreateProduct makes a product in the token's organisation.
func (c *Client) CreateProduct(ctx context.Context, in ProductCreate) (*Product, error) {
	return c.Products().create(ctx, "/v1/products", in)
}

// CreateEnvironment adds an environment to a product.
func (c *Client) CreateEnvironment(ctx context.Context, productID int64, in EnvironmentCreate) (*Environment, error) {
	return c.Environments().create(ctx, fmt.Sprintf("/v1/products/%d/environments", productID), in)
}

// CreateApp adds an app to a product.
func (c *Client) CreateApp(ctx context.Context, productID int64, in AppCreate) (*App, error) {
	return c.Apps().create(ctx, fmt.Sprintf("/v1/products/%d/apps", productID), in)
}

// CreatePersona adds a persona to a product.
func (c *Client) CreatePersona(ctx context.Context, productID int64, in PersonaCreate) (*Persona, error) {
	return c.Personas().create(ctx, fmt.Sprintf("/v1/products/%d/personas", productID), in)
}

// CreateTestAccount adds a test account to a persona.
func (c *Client) CreateTestAccount(ctx context.Context, personaID int64, in TestAccountCreate) (*TestAccount, error) {
	return c.TestAccounts().create(ctx, fmt.Sprintf("/v1/personas/%d/accounts", personaID), in)
}

// CreateNote adds a note to a product.
func (c *Client) CreateNote(ctx context.Context, productID int64, in NoteCreate) (*Note, error) {
	return c.Notes().create(ctx, fmt.Sprintf("/v1/products/%d/notes", productID), in)
}
