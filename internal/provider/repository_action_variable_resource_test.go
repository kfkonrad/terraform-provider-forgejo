package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccRepositoryActionVariableResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_action_var_repo"
}
resource "forgejo_repository_action_variable" "test" {
	repository = forgejo_repository.test.full_name
	name       = "MY_VARIABLE"
	value      = "my_variable_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_action_var_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("name"), knownvalue.StringExact("MY_VARIABLE")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
				},
			},
			// ImportState testing
			{
				ImportState:  true,
				ResourceName: "forgejo_repository_action_variable.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_action_variable.test"]
					repository := strings.Replace(rs.Primary.Attributes["repository"], "/", ":", 1)
					name := rs.Primary.Attributes["name"]

					return fmt.Sprintf("%s:%s", repository, name), nil
				},
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_action_var_repo"
}
resource "forgejo_repository_action_variable" "test" {
	repository = forgejo_repository.test.full_name
	name       = "MY_VARIABLE"
	value      = "my_new_variable_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_action_var_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("name"), knownvalue.StringExact("MY_VARIABLE")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_new_variable_value")),
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccRepositoryActionVariableResource_parentRename verifies that the variable follows its repository through a rename of the
// repository and of its owner, and is replaced only when it is pointed at a
// different repository.
func TestAccRepositoryActionVariableResource_parentRename(t *testing.T) {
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
	name  = "tftest-rvar-other"
}
resource "forgejo_repository_action_variable" "test" {
	repository = forgejo_repository.%s.full_name
	name       = "MY_VARIABLE"
	value      = "my_variable_value"
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-rvar-org", "tftest-rvar-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rvar-org/tftest-rvar-repo")),
					statecheck.CompareValuePairs(
						"forgejo_repository_action_variable.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
					sameRepositoryID.AddStateValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-rvar-org", "tftest-rvar-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_variable.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rvar-org/tftest-rvar-renamed")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
					sameRepositoryID.AddStateValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-rvar-org-renamed", "tftest-rvar-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_variable.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rvar-org-renamed/tftest-rvar-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
					sameRepositoryID.AddStateValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the variable at a different repository
			{
				Config: config("tftest-rvar-org-renamed", "tftest-rvar-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_action_variable.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-rvar-org-renamed/tftest-rvar-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_action_variable.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_repository_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
				},
			},
		},
	})
}
