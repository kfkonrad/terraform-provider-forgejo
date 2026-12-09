package provider_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccRepositoryBranchRuleResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - basic branch rule
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_branch_rule_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository  = forgejo_repository.test.full_name
	protected_branch_pattern   = "main"
	enable_push = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_branch_rule_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("protected_branch_pattern"), knownvalue.StringExact("main")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_push_whitelist"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("require_signed_commits"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("required_approvals"), knownvalue.Int64Exact(0)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_status_check"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_merge_whitelist"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("block_on_rejected_reviews"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("block_on_official_review_requests"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("block_on_outdated_branch"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("protected_file_patterns"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("unprotected_file_patterns"), knownvalue.StringExact("")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("updated_at"), knownvalue.NotNull()),
				},
			},
			// Update testing - enable more protections
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_branch_rule_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository                     = forgejo_repository.test.full_name
	protected_branch_pattern                      = "main"
	enable_push                    = true
	required_approvals             = 2
	dismiss_stale_approvals        = true
	block_on_rejected_reviews      = true
	block_on_outdated_branch       = true
	protected_file_patterns        = "LICENSE;*.lock"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("required_approvals"), knownvalue.Int64Exact(2)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("dismiss_stale_approvals"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("block_on_rejected_reviews"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("block_on_outdated_branch"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("protected_file_patterns"), knownvalue.StringExact("LICENSE;*.lock")),
				},
			},
			// Import testing
			{
				ResourceName: "forgejo_repository_branch_rule.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_branch_rule.test"]
					owner := rs.Primary.Attributes["owner"]
					pattern := rs.Primary.Attributes["protected_branch_pattern"]

					return fmt.Sprintf("%s:%s:%s", owner, "test_branch_rule_repo", pattern), nil
				},
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "protected_branch_pattern",
			},
		},
	})
}

func TestAccRepositoryBranchRuleResource_OrganizationRepository(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - organization repository
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test-branch-rule-org"
}
resource "forgejo_repository" "test" {
	owner     = forgejo_organization.test.name
	name      = "test_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository                = forgejo_repository.test.full_name
	protected_branch_pattern                 = "main"
	enable_push               = true
	require_signed_commits    = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("test-branch-rule-org/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("test-branch-rule-org")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("protected_branch_pattern"), knownvalue.StringExact("main")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("require_signed_commits"), knownvalue.Bool(true)),
				},
			},
			// Import testing for organization repository
			{
				ResourceName: "forgejo_repository_branch_rule.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_branch_rule.test"]
					owner := rs.Primary.Attributes["owner"]
					pattern := rs.Primary.Attributes["protected_branch_pattern"]

					return fmt.Sprintf("%s:%s:%s", owner, "test_repo", pattern), nil
				},
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "protected_branch_pattern",
			},
		},
	})
}

func TestAccRepositoryBranchRuleResource_GlobPattern(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with glob pattern
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_glob_branch_rule_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository  = forgejo_repository.test.full_name
	protected_branch_pattern   = "release/**"
	enable_push = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("protected_branch_pattern"), knownvalue.StringExact("release/**")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("enable_push"), knownvalue.Bool(true)),
				},
			},
		},
	})
}

func TestAccRepositoryBranchRuleResource_PushWhitelistRequiresEnablePush(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Forgejo stores the push whitelist as `enable_push && enable_push_whitelist`,
			// so this combination must be rejected at plan time.
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_branch_rule_whitelist_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository               = forgejo_repository.test.full_name
	protected_branch_pattern = "main"
	enable_push              = false
	enable_push_whitelist    = true
}
`,
				// Terraform hard-wraps diagnostic detail, so match across arbitrary whitespace.
				ExpectError: regexp.MustCompile(`"enable_push_whitelist"\s+can\s+only\s+be\s+enabled\s+when\s+"enable_push"`),
			},
			// The deploy key whitelist has the same dependency.
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_branch_rule_whitelist_repo"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository                 = forgejo_repository.test.full_name
	protected_branch_pattern   = "main"
	enable_push                = true
	enable_push_whitelist      = false
	push_whitelist_deploy_keys = true
}
`,
				ExpectError: regexp.MustCompile(`"push_whitelist_deploy_keys"\s+can\s+only\s+be\s+enabled\s+when\s+both`),
			},
		},
	})
}

// Forgejo silently drops branch protection allowlist entries that lack the
// required repository access. That previously surfaced as "Provider produced
// inconsistent result after apply"; it is now a clear error.
func TestAccRepositoryBranchRuleResource_DroppedAllowlistEntries(t *testing.T) {
	config := func(includesAllRepos bool, mergeUsers string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = "test-branch-rule-dropped-org"
}
resource "forgejo_repository" "test" {
	owner     = forgejo_organization.test.name
	name      = "test_repo"
	auto_init = true
}
resource "forgejo_user" "outsider" {
	login    = "branchruleoutsider"
	email    = "branchruleoutsider@localhost.localdomain"
	password = "passw0rd"
}
resource "forgejo_team" "pushers" {
	organization              = forgejo_organization.test.name
	name                      = "pushers"
	is_admin                  = false
	includes_all_repositories = %t
	permissions {
		code = "write"
	}
	depends_on = [forgejo_repository.test]
}
resource "forgejo_repository_branch_rule" "test" {
	repository               = forgejo_repository.test.full_name
	protected_branch_pattern = "main"
	enable_push              = true
	enable_push_whitelist    = true
	push_whitelist_teams     = [forgejo_team.pushers.name]
	enable_merge_whitelist    = true
	merge_whitelist_usernames = %s
	depends_on = [forgejo_user.outsider]
}
`, includesAllRepos, mergeUsers)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create: the team has no repository access.
			{
				Config:      config(false, `["tfadmin"]`),
				ExpectError: regexp.MustCompile(`(?s)Forgejo did not save "pushers" in\s+"push_whitelist_teams"`),
			},
			// The team has access now; the tainted rule is recreated.
			{
				Config: config(true, `["tfadmin"]`),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("push_whitelist_teams"), knownvalue.SetExact([]knownvalue.Check{
						knownvalue.StringExact("pushers"),
					})),
				},
			},
			// Update: the user has no write access.
			{
				Config:      config(true, `["tfadmin", forgejo_user.outsider.login]`),
				ExpectError: regexp.MustCompile(`(?s)Forgejo did not save "branchruleoutsider" in\s+"merge_whitelist_usernames"`),
			},
		},
	})
}

// TestAccRepositoryBranchRuleResource_parentRename verifies that the branch rule follows
// its repository through a rename of the repository and of its owner, and is
// replaced only when it is pointed at a different repository.
func TestAccRepositoryBranchRuleResource_parentRename(t *testing.T) {
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, repoName, childRepo string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_repository" "test" {
	owner = forgejo_organization.test.name
	name  = %q
	auto_init = true
}
resource "forgejo_repository" "other" {
	owner = forgejo_organization.test.name
	name  = "tftest-brule-other"
	auto_init = true
}
resource "forgejo_repository_branch_rule" "test" {
	repository = forgejo_repository.%s.full_name
	protected_branch_pattern = "main"
	enable_push              = true
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-brule-org", "tftest-brule-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-brule-org/tftest-brule-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-brule-org")),
					statecheck.CompareValuePairs(
						"forgejo_repository_branch_rule.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameRepositoryID.AddStateValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-brule-org", "tftest-brule-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_branch_rule.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-brule-org/tftest-brule-renamed")),
					sameRepositoryID.AddStateValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-brule-org-renamed", "tftest-brule-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_branch_rule.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-brule-org-renamed/tftest-brule-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-brule-org-renamed")),
					sameRepositoryID.AddStateValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the branch rule at a different repository
			{
				Config: config("tftest-brule-org-renamed", "tftest-brule-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_branch_rule.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_branch_rule.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-brule-org-renamed/tftest-brule-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_branch_rule.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
				},
			},
		},
	})
}
