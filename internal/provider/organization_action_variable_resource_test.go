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

func TestAccOrganizationActionVariableResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test_action_var_org"
}
resource "forgejo_organization_action_variable" "test" {
	organization = forgejo_organization.test.name
	name         = "MY_VARIABLE"
	value        = "my_variable_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization"), knownvalue.StringExact("test_action_var_org")),
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("name"), knownvalue.StringExact("MY_VARIABLE")),
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_variable_value")),
				},
			},
			// ImportState testing
			{
				ImportState:  true,
				ResourceName: "forgejo_organization_action_variable.test",
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_organization_action_variable.test"]
					org := rs.Primary.Attributes["organization"]
					name := rs.Primary.Attributes["name"]

					return fmt.Sprintf("%s:%s", org, name), nil
				},
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "name",
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test_action_var_org"
}
resource "forgejo_organization_action_variable" "test" {
	organization = forgejo_organization.test.name
	name         = "MY_VARIABLE"
	value        = "my_new_variable_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization"), knownvalue.StringExact("test_action_var_org")),
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("name"), knownvalue.StringExact("MY_VARIABLE")),
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("value"), knownvalue.StringExact("my_new_variable_value")),
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccOrganizationActionVariableResource_parentRename verifies that the variable follows its
// organization through a rename, and is replaced only when it is pointed at a
// different organization.
func TestAccOrganizationActionVariableResource_parentRename(t *testing.T) {
	sameOrganizationID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, childOrg string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_organization" "other" {
	name = "tftest-ovar-other"
}
resource "forgejo_organization_action_variable" "test" {
	organization = forgejo_organization.%s.name
	name         = "TFTEST_VARIABLE"
	value        = "tftest_value"
}`, orgName, childOrg)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-ovar-org", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-ovar-org")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_variable.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization_id")),
				},
			},
			// Rename the organization
			{
				Config: config("tftest-ovar-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("forgejo_organization_action_variable.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-ovar-renamed")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_variable.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization_id")),
				},
			},
			// Point the variable at a different organization
			{
				Config: config("tftest-ovar-renamed", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization_action_variable.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_variable.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-ovar-other")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_variable.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
				},
			},
		},
	})
}
