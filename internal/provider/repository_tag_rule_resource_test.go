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

func TestAccRepositoryTagRuleResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - basic tag rule
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_tag_rule_repo"
	auto_init = true
}
resource "forgejo_repository_tag_rule" "test" {
	repository            = forgejo_repository.test.full_name
	protected_tag_pattern = "v*"
	whitelist_usernames   = ["tfadmin"]
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_tag_rule_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("protected_tag_pattern"), knownvalue.StringExact("v*")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("whitelist_usernames"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("tfadmin"),
					})),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("updated_at"), knownvalue.NotNull()),
				},
			},
			// Import testing
			{
				ResourceName: "forgejo_repository_tag_rule.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_tag_rule.test"]
					owner := rs.Primary.Attributes["owner"]
					id := rs.Primary.Attributes["id"]

					return fmt.Sprintf("%s:%s:%s", owner, "test_tag_rule_repo", id), nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccRepositoryTagRuleResource_OrganizationRepository(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - organization repository
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test-tag-rule-org"
}
resource "forgejo_repository" "test" {
	owner     = forgejo_organization.test.name
	name      = "test_repo"
	auto_init = true
}
resource "forgejo_repository_tag_rule" "test" {
	repository            = forgejo_repository.test.full_name
	protected_tag_pattern = "v*"
	whitelist_usernames   = ["tfadmin"]
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("test-tag-rule-org/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("test-tag-rule-org")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("protected_tag_pattern"), knownvalue.StringExact("v*")),
				},
			},
			// Import testing for organization repository
			{
				ResourceName: "forgejo_repository_tag_rule.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_tag_rule.test"]
					owner := rs.Primary.Attributes["owner"]
					id := rs.Primary.Attributes["id"]

					return fmt.Sprintf("%s:%s:%s", owner, "test_repo", id), nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccRepositoryTagRuleResource_GlobPattern(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with glob pattern
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_glob_tag_rule_repo"
	auto_init = true
}
resource "forgejo_repository_tag_rule" "test" {
	repository            = forgejo_repository.test.full_name
	protected_tag_pattern = "release/**"
	whitelist_usernames   = ["tfadmin"]
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("protected_tag_pattern"), knownvalue.StringExact("release/**")),
				},
			},
		},
	})
}

// Forgejo only reports allowlisted users and teams that have read access to
// the repository. Entries without access are stored and enforced but omitted
// from the API response, which previously caused "Provider produced
// inconsistent result after apply".
func TestAccRepositoryTagRuleResource_AllowlistWithoutRepoAccess(t *testing.T) {
	config := func(includesAllRepos bool, teams string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = "test-tag-rule-hidden-org"
}
resource "forgejo_repository" "test" {
	owner     = forgejo_organization.test.name
	name      = "test_repo"
	auto_init = true
}
resource "forgejo_user" "outsider" {
	login    = "tagruleoutsider"
	email    = "tagruleoutsider@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_team" "release" {
	organization              = forgejo_organization.test.name
	name                      = "release-managers"
	is_admin                  = false
	includes_all_repositories = %t
	permissions {
		code = "read"
	}
	depends_on = [forgejo_repository.test]
}
resource "forgejo_repository_tag_rule" "test" {
	repository            = forgejo_repository.test.full_name
	protected_tag_pattern = "v*"
	whitelist_usernames   = ["tfadmin", forgejo_user.outsider.login]
	whitelist_teams       = %s
}
`, includesAllRepos, teams)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Team and user without repository access: Forgejo hides them, the
			// provider keeps them. The implicit post-apply plan also checks that
			// refresh does not drop them.
			{
				Config: config(false, "[forgejo_team.release.name]"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("whitelist_teams"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("release-managers"),
					})),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("whitelist_usernames"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("tfadmin"),
						knownvalue.StringExact("tagruleoutsider"),
					})),
				},
			},
			// Granting the team access makes it visible; nothing changes.
			{
				Config: config(true, "[forgejo_team.release.name]"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("whitelist_teams"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("release-managers"),
					})),
				},
			},
			// Removing a visible team is still applied and reflected.
			{
				Config: config(true, `["Owners"]`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("whitelist_teams"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("Owners"),
					})),
				},
			},
		},
	})
}

// TestAccRepositoryTagRuleResource_parentRename verifies that the tag rule follows
// its repository through a rename of the repository and of its owner, and is
// replaced only when it is pointed at a different repository.
func TestAccRepositoryTagRuleResource_parentRename(t *testing.T) {
	sameID := statecheck.CompareValue(compare.ValuesSame())
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())
	differentID := statecheck.CompareValue(compare.ValuesDiffer())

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
	name  = "tftest-trule-other"
}
resource "forgejo_repository_tag_rule" "test" {
	repository            = forgejo_repository.%s.full_name
	protected_tag_pattern = "v*"
	whitelist_usernames   = ["tfadmin"]
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-trule-org", "tftest-trule-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-trule-org/tftest-trule-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-trule-org")),
					statecheck.CompareValuePairs(
						"forgejo_repository_tag_rule.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository_id")),
					differentID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-trule-org", "tftest-trule-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_tag_rule.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-trule-org/tftest-trule-renamed")),
					sameID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-trule-org-renamed", "tftest-trule-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_tag_rule.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-trule-org-renamed/tftest-trule-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-trule-org-renamed")),
					sameID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the tag rule at a different repository
			{
				Config: config("tftest-trule-org-renamed", "tftest-trule-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_tag_rule.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_tag_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-trule-org-renamed/tftest-trule-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_tag_rule.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					differentID.AddStateValue("forgejo_repository_tag_rule.test", tfjsonpath.New("id")),
				},
			},
		},
	})
}
