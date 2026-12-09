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

func TestAccTeamResource_Granular(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing with permissions block
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_org"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "developers"
	is_admin     = false
	permissions {
		code   = "write"
		issues = "read"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest_team_org")),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("name"), knownvalue.StringExact("developers")),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("is_admin"), knownvalue.Bool(false)),
				},
			},
			// Update and Read testing - change permissions
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_org"
}

resource "forgejo_team" "test" {
	organization              = forgejo_organization.test.name
	name                      = "developers"
	description               = "Development team"
	can_create_org_repo       = true
	includes_all_repositories = true
	is_admin                  = false
	permissions {
		code   = "write"
		issues = "write"
		pulls  = "write"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest_team_org")),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("name"), knownvalue.StringExact("developers")),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("description"), knownvalue.StringExact("Development team")),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("can_create_org_repo"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("includes_all_repositories"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("is_admin"), knownvalue.Bool(false)),
				},
			},
			// Re-plan to ensure no drift
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_org"
}

resource "forgejo_team" "test" {
	organization              = forgejo_organization.test.name
	name                      = "developers"
	description               = "Development team"
	can_create_org_repo       = true
	includes_all_repositories = true
	is_admin                  = false
	permissions {
		code   = "write"
		issues = "write"
		pulls  = "write"
	}
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false, // Should not plan any changes
			},
		},
	})
}

func TestAccTeamResource_Admin(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create team with admin permission
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_admin"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "admins"
	is_admin     = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("is_admin"), knownvalue.Bool(true)),
				},
			},
			// Re-plan to ensure no drift
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_admin"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "admins"
	is_admin     = true
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false, // Should not plan any changes
			},
		},
	})
}

func TestAccTeamResource_GranularMinimal(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with is_admin=false but minimal permissions block
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_minimal"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "readers"
	is_admin     = false
	permissions {
		code = "read"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("is_admin"), knownvalue.Bool(false)),
				},
			},
			// Re-plan to ensure no drift
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_minimal"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "readers"
	is_admin     = false
	permissions {
		code = "read"
	}
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false, // Should not plan any changes
			},
		},
	})
}

func TestAccTeamResource_AdminIgnoresPermissions(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create team with is_admin=true and permissions block - should work, permissions ignored
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_ignore"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "managers"
	is_admin     = true
	permissions {
		code = "write"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("is_admin"), knownvalue.Bool(true)),
				},
			},
			// Re-plan to ensure no drift (permissions block should be ignored)
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_ignore"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "managers"
	is_admin     = true
	permissions {
		code = "write"
	}
}
`,
				PlanOnly:           true,
				ExpectNonEmptyPlan: false, // Should not plan any changes
			},
		},
	})
}

func TestAccTeamResource_GranularRequired(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Try to create team with is_admin=false but no permissions block - should error
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_required"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "invalid"
	is_admin     = false
}
`,
				ExpectError: regexp.MustCompile("Invalid permission configuration"),
			},
		},
	})
}

func TestAccTeamResource_Import(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create a team
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "tftest_team_import"
}

resource "forgejo_team" "test" {
	organization = forgejo_organization.test.name
	name         = "importable"
	is_admin     = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("name"), knownvalue.StringExact("importable")),
				},
			},
			// Import the team using organization:team_name
			{
				ResourceName: "forgejo_team.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					// Get the organization and name from the state
					rs := s.RootModule().Resources["forgejo_team.test"]
					org := rs.Primary.Attributes["organization"]
					name := rs.Primary.Attributes["name"]
					return fmt.Sprintf("%s:%s", org, name), nil
				},
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"description", "can_create_org_repo", "includes_all_repositories"}, // These fields are computed/default
			},
		},
	})
}

// TestAccTeamResource_parentRename verifies that the team follows its
// organization through a rename, and is replaced only when it is pointed at a
// different organization.
func TestAccTeamResource_parentRename(t *testing.T) {
	sameID := statecheck.CompareValue(compare.ValuesSame())
	differentID := statecheck.CompareValue(compare.ValuesDiffer())
	sameOrganizationID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, childOrg string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_organization" "other" {
	name = "tftest-team-other"
}
resource "forgejo_team" "test" {
	organization = forgejo_organization.%s.name
	name         = "tftest"
	is_admin     = true
}`, orgName, childOrg)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-team-org", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-team-org")),
					statecheck.CompareValuePairs(
						"forgejo_team.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_team.test", tfjsonpath.New("organization_id")),
					sameID.AddStateValue("forgejo_team.test", tfjsonpath.New("id")),
					differentID.AddStateValue("forgejo_team.test", tfjsonpath.New("id")),
				},
			},
			// Rename the organization
			{
				Config: config("tftest-team-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("forgejo_team.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-team-renamed")),
					statecheck.CompareValuePairs(
						"forgejo_team.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_team.test", tfjsonpath.New("organization_id")),
					sameID.AddStateValue("forgejo_team.test", tfjsonpath.New("id")),
				},
			},
			// Point the team at a different organization
			{
				Config: config("tftest-team-renamed", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_team.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_team.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-team-other")),
					statecheck.CompareValuePairs(
						"forgejo_team.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					differentID.AddStateValue("forgejo_team.test", tfjsonpath.New("id")),
				},
			},
		},
	})
}
