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

func TestAccRepositoryRunnerResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_runner_repo"
	auto_init = true
}
resource "forgejo_repository_runner" "test" {
	repository = forgejo_repository.test.full_name
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_runner_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("token"), knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccRepositoryRunnerResource_parentRename verifies that the registration token follows
// its repository through a rename of the repository and of its owner, and is
// replaced only when it is pointed at a different repository.
func TestAccRepositoryRunnerResource_parentRename(t *testing.T) {
	sameToken := statecheck.CompareValue(compare.ValuesSame())
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())
	differentToken := statecheck.CompareValue(compare.ValuesDiffer())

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
	name  = "tftest-runner-other"
}
resource "forgejo_repository_runner" "test" {
	repository = forgejo_repository.%s.full_name
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-runner-org", "tftest-runner-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-runner-org/tftest-runner-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-runner-org")),
					statecheck.CompareValuePairs(
						"forgejo_repository_runner.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameToken.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("token")),
					sameRepositoryID.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("repository_id")),
					differentToken.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("token")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-runner-org", "tftest-runner-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_runner.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-runner-org/tftest-runner-renamed")),
					sameToken.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("token")),
					sameRepositoryID.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-runner-org-renamed", "tftest-runner-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_runner.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-runner-org-renamed/tftest-runner-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-runner-org-renamed")),
					sameToken.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("token")),
					sameRepositoryID.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the registration token at a different repository
			{
				Config: config("tftest-runner-org-renamed", "tftest-runner-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_runner.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_runner.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-runner-org-renamed/tftest-runner-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_runner.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					differentToken.AddStateValue("forgejo_repository_runner.test", tfjsonpath.New("token")),
				},
			},
		},
	})
}
