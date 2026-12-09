package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccRepositoryActionSecretResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name        = "test_repo"
}
resource "forgejo_repository_action_secret" "test" {
	repository = forgejo_repository.test.full_name
	name       = "my_secret"
	data       = "my_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_secret")),
					statecheck.ExpectSensitiveValue("forgejo_repository_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Recreate and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name        = "test_repo"
}
resource "forgejo_repository_action_secret" "test" {
	repository = forgejo_repository.test.full_name
	name       = "my_new_secret"
	data       = "my_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_new_secret")),
					statecheck.ExpectSensitiveValue("forgejo_repository_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name        = "test_repo"
}
resource "forgejo_repository_action_secret" "test" {
	repository = forgejo_repository.test.full_name
	name       = "my_new_secret"
	data       = "my_new_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_new_secret")),
					statecheck.ExpectSensitiveValue("forgejo_repository_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccRepositoryActionSecretResource_parentRename verifies that the secret follows its repository through a rename of the
// repository and of its owner, and is replaced only when it is pointed at a
// different repository.
func TestAccRepositoryActionSecretResource_parentRename(t *testing.T) {
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, repoName, childRepo string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_repository" "test" {
	owner = forgejo_organization.test.name
	name  = %q
}
resource "forgejo_repository" "other" {
	owner = forgejo_organization.test.name
	name  = "tftest-rsecret-other"
}
resource "forgejo_repository_action_secret" "test" {
	repository = forgejo_repository.%s.full_name
	name       = "my_secret"
	data       = "my_secret_value"
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-rsecret-org", "tftest-rsecret-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rsecret-org/tftest-rsecret-repo")),
					statecheck.CompareValuePairs(
						"forgejo_repository_action_secret.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					sameRepositoryID.AddStateValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-rsecret-org", "tftest-rsecret-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_secret.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rsecret-org/tftest-rsecret-renamed")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					sameRepositoryID.AddStateValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-rsecret-org-renamed", "tftest-rsecret-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_secret.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rsecret-org-renamed/tftest-rsecret-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					sameRepositoryID.AddStateValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the secret at a different repository
			{
				Config: config("tftest-rsecret-org-renamed", "tftest-rsecret-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_secret.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rsecret-org-renamed/tftest-rsecret-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_action_secret.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_repository_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
		},
	})
}
