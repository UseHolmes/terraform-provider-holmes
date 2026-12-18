package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func plannedRepository(productID int64, fullName string) repositoryModel {
	return repositoryModel{
		ID: types.StringUnknown(), ProductID: types.Int64Value(productID), RepoID: types.StringUnknown(),
		FullName: types.StringValue(fullName), TestPullRequests: types.BoolValue(false), EnvironmentID: types.Int64Null(),
		TargetBranchPattern: types.StringValue(""), PostPRCheck: types.BoolValue(true),
	}
}

func TestRepositoryLifecycle(t *testing.T) {
	h := newHarness(t, newRepositoryResource)
	product := makeProduct(t, h)
	repoIDs := h.fake.InstallGitHub("Example/Shop")

	// PR testing on the product's staging environment, with the check on the pull request.
	planned := plannedRepository(product.ID, "example/shop")
	planned.TestPullRequests = types.BoolValue(true)
	planned.EnvironmentID = types.Int64Value(*product.EnvironmentID)
	state := h.create(planned, planned)
	var created repositoryModel
	h.get(state, &created)
	if created.RepoID.ValueString() != repoIDs[0] || created.ID.ValueString() != itoa(product.ID)+"/"+repoIDs[0] {
		t.Fatalf("created = %+v, want repo id %s", created, repoIDs[0])
	}
	// GitHub spells it Example/Shop; the configured spelling stays, so plans show no drift.
	if created.FullName.ValueString() != "example/shop" || !created.PostPRCheck.ValueBool() {
		t.Fatalf("created = %+v", created)
	}
	if body := h.lastBody("POST"); body["environment_id"] != float64(*product.EnvironmentID) || body["test_pull_requests"] != true {
		t.Fatalf("POST body = %v", body)
	}

	h.fake.ResetRequests()
	narrowed := created
	narrowed.TargetBranchPattern = types.StringValue("main")
	narrowed.PostPRCheck = types.BoolValue(false)
	state = h.update(state, narrowed, narrowed)
	assertKeys(t, h.lastBody("PATCH"), "target_branch_pattern", "post_pr_check")
	saved := h.fake.Repository(product.ID, repoIDs[0])
	if saved["target_branch_pattern"] != "main" || saved["post_pr_check"] != false {
		t.Fatalf("saved = %v", saved)
	}

	var read repositoryModel
	h.get(h.read(state), &read)
	if read != narrowed {
		t.Fatalf("read = %+v, want %+v", read, narrowed)
	}

	h.delete(state)
	if h.fake.Repository(product.ID, repoIDs[0]) != nil {
		t.Fatal("delete left the repository linked")
	}
	h.fake.UnlinkRepository(product.ID, repoIDs[0])
	if after := h.read(state); !after.Raw.IsNull() {
		t.Fatalf("read after a 404 kept the repository in state: %v", after.Raw)
	}
}

func TestRepositoryRefusals(t *testing.T) {
	h := newHarness(t, newRepositoryResource)
	product := makeProduct(t, h)

	_, diags := h.tryCreate(plannedRepository(product.ID, "example/shop"), plannedRepository(product.ID, "example/shop"))
	assertRefused(t, diags, "409", "Connect GitHub in Holmes first: Settings › Integrations")

	h.fake.InstallGitHub("example/shop")
	unknown := plannedRepository(product.ID, "example/other")
	_, diags = h.tryCreate(unknown, unknown)
	assertRefused(t, diags, "422", "example/other isn't in the Holmes GitHub app's repositories")

	noEnvironment := plannedRepository(product.ID, "example/shop")
	noEnvironment.TestPullRequests = types.BoolValue(true)
	_, diags = h.tryCreate(noEnvironment, noEnvironment)
	assertRefused(t, diags, "422", "Pick the environment Holmes tests pull requests on")

	linked := plannedRepository(product.ID, "example/shop")
	h.create(linked, linked)
	_, diags = h.tryCreate(linked, linked)
	assertRefused(t, diags, "409", "example/shop is already linked to this product")
}

func TestRepositoryImport(t *testing.T) {
	h := newHarness(t, newRepositoryResource)
	product := makeProduct(t, h)
	repoIDs := h.fake.InstallGitHub("example/shop")
	planned := plannedRepository(product.ID, "example/shop")
	h.create(planned, planned)

	id := itoa(product.ID) + "/" + repoIDs[0]
	imported, ok := h.importID(id)
	if !ok {
		t.Fatalf("import of %s failed", id)
	}
	var read repositoryModel
	h.get(h.read(imported), &read)
	if read.ID.ValueString() != id || read.FullName.ValueString() != "example/shop" || read.ProductID.ValueInt64() != product.ID {
		t.Fatalf("imported = %+v", read)
	}
	for _, bad := range []string{"42", "abc/1", "1/", ""} {
		if _, ok := h.importID(bad); ok {
			t.Errorf("import of %q succeeded", bad)
		}
	}
	var repoID types.String
	if diags := imported.GetAttribute(h.ctx, path.Root("repo_id"), &repoID); diags.HasError() || repoID.ValueString() != repoIDs[0] {
		t.Fatalf("repo_id = %v, %v", repoID, diags)
	}
}
