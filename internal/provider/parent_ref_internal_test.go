package provider

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// upgradedState runs a parent reference state upgrader without a configured
// client and decodes the result with the current schema of the resource.
func upgradedState(t *testing.T, r resource.Resource, upgrader resource.StateUpgrader, prior string) map[string]tftypes.Value {
	t.Helper()

	ctx := context.Background()

	var schemaResp resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

	var resp resource.UpgradeStateResponse
	upgrader.StateUpgrader(ctx, resource.UpgradeStateRequest{
		RawState: &tfprotov6.RawState{JSON: []byte(prior)},
	}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
	}
	if resp.DynamicValue == nil {
		t.Fatal("upgrader did not return a state")
	}

	value, err := resp.DynamicValue.Unmarshal(schemaResp.Schema.Type().TerraformType(ctx))
	if err != nil {
		t.Fatalf("upgraded state does not match the current schema: %s", err)
	}

	attrs := map[string]tftypes.Value{}
	if err := value.As(&attrs); err != nil {
		t.Fatal(err)
	}

	return attrs
}

func TestUpgradeParentRefState_repositoryID(t *testing.T) {
	r := &repositoryLabelResource{}

	attrs := upgradedState(t, r, r.UpgradeState(context.Background())[0], `{
		"id": 7,
		"repository": "org/repo",
		"owner": "org",
		"name": "bug",
		"color": "d73a4a",
		"description": "",
		"exclusive": false,
		"is_archived": false,
		"url": "http://localhost:3000/api/v1/repos/org/repo/labels/7"
	}`)

	var repository string
	if err := attrs["repository"].As(&repository); err != nil || repository != "org/repo" {
		t.Errorf("repository = %q (%v), want org/repo", repository, err)
	}
	// Without a client the ID cannot be looked up; Read fills it in later
	if !attrs["repository_id"].IsNull() {
		t.Errorf("repository_id = %s, want null", attrs["repository_id"])
	}
}

func TestSplitRepositoryName(t *testing.T) {
	for _, name := range []string{"", "repo", "/repo", "owner/", "a/b/c"} {
		if _, _, err := splitRepositoryName(name); err == nil {
			t.Errorf("splitRepositoryName(%q) succeeded, want error", name)
		}
	}

	owner, repo, err := splitRepositoryName("owner/repo")
	if err != nil || owner != "owner" || repo != "repo" {
		t.Errorf("splitRepositoryName(owner/repo) = %q, %q, %v", owner, repo, err)
	}
}

// TestUpgradeParentRefState_allResources feeds every resource with a parent
// reference a version 0 state (its current attributes without the one added
// in version 1) and checks that the upgraded state fits the current schema.
func TestUpgradeParentRefState_allResources(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		resource resource.Resource
		added    string
		kept     string
	}{
		{&repositoryLabelResource{}, "repository_id", "repository"},
		{&repositoryBranchRuleResource{}, "repository_id", "repository"},
		{&repositoryTagRuleResource{}, "repository_id", "repository"},
		{&repositoryWebhookResource{}, "repository_id", "repository"},
		{&repositoryRunnerResource{}, "repository_id", "repository"},
		{&deployKeyResource{}, "repository", "repository_id"},
		{&collaboratorResource{}, "repository", "repository_id"},
		{&repositoryActionSecretResource{}, "repository", "repository_id"},
		{&repositoryActionVariableResource{}, "repository", "repository_id"},
		{&teamResource{}, "organization_id", "organization"},
		{&organizationActionSecretResource{}, "organization_id", "organization"},
		{&organizationActionVariableResource{}, "organization_id", "organization"},
		{&organizationRunnerResource{}, "organization_id", "organization"},
	} {
		var metadata resource.MetadataResponse
		tc.resource.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "forgejo"}, &metadata)

		t.Run(metadata.TypeName, func(t *testing.T) {
			var schemaResp resource.SchemaResponse
			tc.resource.Schema(ctx, resource.SchemaRequest{}, &schemaResp)

			if schemaResp.Schema.Version != 1 {
				t.Fatalf("schema version = %d, want 1", schemaResp.Schema.Version)
			}

			prior := map[string]any{}
			for name := range schemaResp.Schema.Attributes {
				prior[name] = nil
			}
			delete(prior, tc.added)
			if tc.kept == "repository_id" {
				prior[tc.kept] = 42
			} else {
				prior[tc.kept] = "parent"
			}

			raw, err := json.Marshal(prior)
			if err != nil {
				t.Fatal(err)
			}

			upgrader, ok := tc.resource.(resource.ResourceWithUpgradeState)
			if !ok {
				t.Fatal("resource does not upgrade state")
			}

			attrs := upgradedState(t, tc.resource, upgrader.UpgradeState(ctx)[0], string(raw))
			if attrs[tc.kept].IsNull() {
				t.Errorf("%s was lost", tc.kept)
			}
			if _, ok := attrs[tc.added]; !ok {
				t.Errorf("%s is missing", tc.added)
			}
		})
	}
}
