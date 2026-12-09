package provider_test

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccCollaboratorResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name  = "test_repo"
}
resource "forgejo_user" "test" {
	login    = "tftest"
	email    = "tftest@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_collaborator" "test" {
	repository = forgejo_repository.test.full_name
	user       = forgejo_user.test.login
	permission = "read"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("user"), knownvalue.StringExact("tftest")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("read")),
				},
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name  = "test_repo"
}
resource "forgejo_user" "test" {
	login    = "tftest"
	email    = "tftest@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_collaborator" "test" {
	repository = forgejo_repository.test.full_name
	user       = forgejo_user.test.login
	permission = "write"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("user"), knownvalue.StringExact("tftest")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("write")),
				},
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name  = "test_repo"
}
resource "forgejo_user" "test" {
	login    = "tftest"
	email    = "tftest@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_collaborator" "test" {
	repository = forgejo_repository.test.full_name
	user       = forgejo_user.test.login
	permission = "admin"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("user"), knownvalue.StringExact("tftest")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("admin")),
				},
			},
			// Import testing
			{
				ResourceName: "forgejo_collaborator.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					repoRS := s.RootModule().Resources["forgejo_repository.test"]
					collabRS := s.RootModule().Resources["forgejo_collaborator.test"]
					owner := repoRS.Primary.Attributes["owner"]
					repoName := repoRS.Primary.Attributes["name"]
					username := collabRS.Primary.Attributes["user"]
					return fmt.Sprintf("%s:%s:%s", owner, repoName, username), nil
				},
				ImportStateCheck: func(s []*terraform.InstanceState) error {
					if len(s) != 1 {
						return fmt.Errorf("expected 1 state, got %d", len(s))
					}
					if got := s[0].Attributes["repository"]; got != "tfadmin/test_repo" {
						return fmt.Errorf("expected repository tfadmin/test_repo, got %q", got)
					}
					if _, ok := s[0].Attributes["repository_id"]; !ok {
						return fmt.Errorf("repository_id not found in state")
					}
					if _, ok := s[0].Attributes["user"]; !ok {
						return fmt.Errorf("user not found in state")
					}
					if _, ok := s[0].Attributes["permission"]; !ok {
						return fmt.Errorf("permission not found in state")
					}
					return nil
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccCollaboratorResource_parentRename verifies that the collaborator follows its repository through a rename of the
// repository and of its owner, and is replaced only when it is pointed at a
// different repository.
func TestAccCollaboratorResource_parentRename(t *testing.T) {
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, repoName, childRepo string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_user" "test" {
	login    = "tftest-collab-user"
	email    = "tftest-collab-user@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_repository" "test" {
	owner = forgejo_organization.test.name
	name  = %q
}
resource "forgejo_repository" "other" {
	owner = forgejo_organization.test.name
	name  = "tftest-collab-other"
}
resource "forgejo_collaborator" "test" {
	repository = forgejo_repository.%s.full_name
	user       = forgejo_user.test.login
	permission = "write"
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-collab-org", "tftest-collab-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-collab-org/tftest-collab-repo")),
					statecheck.CompareValuePairs(
						"forgejo_collaborator.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("write")),
					sameRepositoryID.AddStateValue("forgejo_collaborator.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-collab-org", "tftest-collab-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_collaborator.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-collab-org/tftest-collab-renamed")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("write")),
					sameRepositoryID.AddStateValue("forgejo_collaborator.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-collab-org-renamed", "tftest-collab-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_collaborator.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-collab-org-renamed/tftest-collab-repo")),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("write")),
					sameRepositoryID.AddStateValue("forgejo_collaborator.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the collaborator at a different repository
			{
				Config: config("tftest-collab-org-renamed", "tftest-collab-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_collaborator.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-collab-org-renamed/tftest-collab-other")),
					statecheck.CompareValuePairs(
						"forgejo_collaborator.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_collaborator.test", tfjsonpath.New("permission"), knownvalue.StringExact("write")),
				},
			},
		},
	})
}
