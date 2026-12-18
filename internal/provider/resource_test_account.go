package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*testAccountResource)(nil)
	_ resource.ResourceWithImportState = (*testAccountResource)(nil)
)

type testAccountResource struct{ clientHolder }

func newTestAccountResource() resource.Resource { return &testAccountResource{} }

// password and mfa_secret are write-only (Terraform 1.11+): Holmes never returns them, and write-only keeps them out of state and plan files too.
type testAccountModel struct {
	ID                 types.Int64  `tfsdk:"id"`
	PersonaID          types.Int64  `tfsdk:"persona_id"`
	EnvironmentID      types.Int64  `tfsdk:"environment_id"`
	Username           types.String `tfsdk:"username"`
	LoginMethod        types.String `tfsdk:"login_method"`
	MFAMethod          types.String `tfsdk:"mfa_method"`
	LoginInstructions  types.String `tfsdk:"login_instructions"`
	Password           types.String `tfsdk:"password"`
	PasswordWOVersion  types.Int64  `tfsdk:"password_wo_version"`
	MFASecret          types.String `tfsdk:"mfa_secret"`
	MFASecretWOVersion types.Int64  `tfsdk:"mfa_secret_wo_version"`
	HasPassword        types.Bool   `tfsdk:"has_password"`
	HasMFASecret       types.Bool   `tfsdk:"has_mfa_secret"`
}

// fill copies what the API answers. The write-only fields stay null in state.
func (m *testAccountModel) fill(a *client.TestAccount) {
	m.ID = types.Int64Value(a.ID)
	m.PersonaID = types.Int64Value(a.PersonaID)
	m.EnvironmentID = types.Int64Value(a.EnvironmentID)
	m.Username = types.StringValue(a.Username)
	m.LoginMethod = types.StringValue(a.LoginMethod)
	m.MFAMethod = types.StringPointerValue(a.MFAMethod)
	m.LoginInstructions = types.StringPointerValue(a.LoginInstructions)
	m.Password = types.StringNull()
	m.MFASecret = types.StringNull()
	m.HasPassword = types.BoolValue(a.HasPassword)
	m.HasMFASecret = types.BoolValue(a.HasMFASecret)
}

// configSecrets reads the write-only values, which only the config holds.
func configSecrets(ctx context.Context, config tfsdk.Config) (types.String, types.String, diag.Diagnostics) {
	var password, mfaSecret types.String
	diags := config.GetAttribute(ctx, path.Root("password"), &password)
	diags.Append(config.GetAttribute(ctx, path.Root("mfa_secret"), &mfaSecret)...)
	return password, mfaSecret, diags
}

func (r *testAccountResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_test_account"
}

func (r *testAccountResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A persona's test account on one environment. Holmes stores the password and MFA secret encrypted and never returns them.",
		Attributes: map[string]schema.Attribute{
			"id": idAttribute(),
			"persona_id": schema.Int64Attribute{
				MarkdownDescription: "Id of the persona. Changing it moves the account to that persona, without replacing it.",
				Required:            true,
			},
			"environment_id": parentIDAttribute("Id of the environment."),
			"username":       schema.StringAttribute{MarkdownDescription: "Username or e-mail address to sign in with.", Required: true},
			"login_method": schema.StringAttribute{
				MarkdownDescription: "How the account signs in, such as `credentials`. Holmes picks one when left out.",
				Optional:            true,
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"mfa_method":         schema.StringAttribute{MarkdownDescription: "Second sign-in step, if any.", Optional: true},
			"login_instructions": schema.StringAttribute{MarkdownDescription: "Extra words on how to sign in.", Optional: true},
			"password": schema.StringAttribute{
				MarkdownDescription: "Password. Write-only and sensitive: it never lands in Terraform state or plan files. Sent on create and when `password_wo_version` changes. Needs Terraform 1.11 or newer.",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"password_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change this number to send a new `password`. Terraform can't see when a write-only value changed.",
				Optional:            true,
			},
			"mfa_secret": schema.StringAttribute{
				MarkdownDescription: "Authenticator secret. Write-only and sensitive: it never lands in Terraform state or plan files. Sent on create and when `mfa_secret_wo_version` changes. Needs Terraform 1.11 or newer.",
				Optional:            true,
				Sensitive:           true,
				WriteOnly:           true,
			},
			"mfa_secret_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change this number to send a new `mfa_secret`. Terraform can't see when a write-only value changed.",
				Optional:            true,
			},
			"has_password":   schema.BoolAttribute{MarkdownDescription: "Whether Holmes has a password for this account.", Computed: true},
			"has_mfa_secret": schema.BoolAttribute{MarkdownDescription: "Whether Holmes has an MFA secret for this account.", Computed: true},
		},
	}
}

func (r *testAccountResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan testAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	password, mfaSecret, diags := configSecrets(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateTestAccount(ctx, plan.PersonaID.ValueInt64(), client.TestAccountCreate{
		EnvironmentID:     plan.EnvironmentID.ValueInt64(),
		Username:          plan.Username.ValueString(),
		LoginMethod:       optionalString(plan.LoginMethod),
		MFAMethod:         optionalString(plan.MFAMethod),
		LoginInstructions: optionalString(plan.LoginInstructions),
		Password:          optionalString(password),
		MFASecret:         optionalString(mfaSecret),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create test account", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *testAccountResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state testAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.TestAccounts().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "test account")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *testAccountResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state testAccountModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	password, mfaSecret, diags := configSecrets(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	if !plan.PersonaID.Equal(state.PersonaID) {
		fields["persona_id"] = plan.PersonaID.ValueInt64()
	}
	changeString(fields, "username", plan.Username, state.Username)
	changeString(fields, "login_method", plan.LoginMethod, state.LoginMethod)
	changeString(fields, "mfa_method", plan.MFAMethod, state.MFAMethod)
	changeString(fields, "login_instructions", plan.LoginInstructions, state.LoginInstructions)
	// A write-only value is sent again only when its version number changes.
	if !plan.PasswordWOVersion.Equal(state.PasswordWOVersion) && !password.IsNull() {
		fields["password"] = password.ValueString()
	}
	if !plan.MFASecretWOVersion.Equal(state.MFASecretWOVersion) && !mfaSecret.IsNull() {
		fields["mfa_secret"] = mfaSecret.ValueString()
	}

	updated, err := r.client.TestAccounts().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update test account", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *testAccountResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state testAccountModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.TestAccounts().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete test account", err)
	}
}
