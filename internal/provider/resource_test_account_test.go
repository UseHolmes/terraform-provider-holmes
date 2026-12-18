package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

const secretPassword = "pa55-word-example"

func TestTestAccountSecretsAreWriteOnly(t *testing.T) {
	h := newHarness(t, newTestAccountResource)
	product := makeProduct(t, h)
	persona, err := h.client.CreatePersona(h.ctx, product.ID, client.PersonaCreate{Handle: "customer", Name: "Customer"})
	if err != nil {
		t.Fatal(err)
	}

	// Terraform puts write-only values only in the config; the plan holds null.
	planned := testAccountModel{
		ID: types.Int64Unknown(), PersonaID: types.Int64Value(persona.ID), EnvironmentID: types.Int64Value(*product.EnvironmentID),
		Username: types.StringValue("qa@example.com"), LoginMethod: types.StringUnknown(),
		MFAMethod: types.StringNull(), LoginInstructions: types.StringNull(),
		Password: types.StringNull(), PasswordWOVersion: types.Int64Value(1),
		MFASecret: types.StringNull(), MFASecretWOVersion: types.Int64Null(),
		HasPassword: types.BoolUnknown(), HasMFASecret: types.BoolUnknown(),
	}
	config := planned
	config.Password = types.StringValue(secretPassword)

	state := h.create(planned, config)
	if got := h.lastBody("POST")["password"]; got != secretPassword {
		t.Fatalf("create sent password %v", got)
	}
	var created testAccountModel
	h.get(state, &created)
	if !created.Password.IsNull() || !created.HasPassword.ValueBool() || created.LoginMethod.ValueString() != "credentials" {
		t.Fatalf("created = %+v, want no password in state and has_password true", created)
	}
	id := created.ID.ValueInt64()
	if h.fake.SecretsOf(id).Password != secretPassword {
		t.Fatal("fake did not store the password")
	}

	// Read sends nothing and keeps the password out of state.
	h.fake.ResetRequests()
	var read testAccountModel
	h.get(h.read(state), &read)
	if !read.Password.IsNull() || !read.HasPassword.ValueBool() {
		t.Fatalf("read = %+v", read)
	}
	for _, req := range h.fake.Requests() {
		if req.Body != nil {
			t.Fatalf("read sent a body: %v", req.Body)
		}
	}

	// An update that leaves password_wo_version alone does not send the password.
	h.fake.ResetRequests()
	renamed := created
	renamed.Username = types.StringValue("qa2@example.com")
	renamedConfig := renamed
	renamedConfig.Password = types.StringValue("a-different-password")
	state = h.update(state, renamed, renamedConfig)
	assertKeys(t, h.lastBody("PATCH"), "username")
	if h.fake.SecretsOf(id).Password != secretPassword {
		t.Fatal("password changed without a version bump")
	}

	// Bumping the version sends the new password.
	h.fake.ResetRequests()
	rotated := renamed
	rotated.PasswordWOVersion = types.Int64Value(2)
	rotatedConfig := rotated
	rotatedConfig.Password = types.StringValue("a-different-password")
	state = h.update(state, rotated, rotatedConfig)
	assertKeys(t, h.lastBody("PATCH"), "password")
	if h.fake.SecretsOf(id).Password != "a-different-password" {
		t.Fatal("password was not rotated")
	}
	var after testAccountModel
	h.get(state, &after)
	if !after.Password.IsNull() || after.PasswordWOVersion.ValueInt64() != 2 {
		t.Fatalf("after rotation = %+v", after)
	}

	h.delete(state)
	h.assertGoneAfterRemoval("accounts", id, state)
}
