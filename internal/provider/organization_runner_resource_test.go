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

func TestAccOrganizationRunnerResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test-runner-org"
}
resource "forgejo_organization_runner" "test" {
	organization = forgejo_organization.test.name
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_runner.test", tfjsonpath.New("organization"), knownvalue.StringExact("test-runner-org")),
					statecheck.ExpectKnownValue("forgejo_organization_runner.test", tfjsonpath.New("token"), knownvalue.NotNull()),
				},
			},
		},
	})
}

// TestAccOrganizationRunnerResource_parentRename verifies that the runner registration token follows its
// organization through a rename, and is replaced only when it is pointed at a
// different organization.
func TestAccOrganizationRunnerResource_parentRename(t *testing.T) {
	sameToken := statecheck.CompareValue(compare.ValuesSame())
	sameOrganizationID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, childOrg string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_organization" "other" {
	name = "tftest-orunner-other"
}
resource "forgejo_organization_runner" "test" {
	organization = forgejo_organization.%s.name
}`, orgName, childOrg)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-orunner-org", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_runner.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-orunner-org")),
					statecheck.CompareValuePairs(
						"forgejo_organization_runner.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_runner.test", tfjsonpath.New("organization_id")),
					sameToken.AddStateValue("forgejo_organization_runner.test", tfjsonpath.New("token")),
				},
			},
			// Rename the organization
			{
				Config: config("tftest-orunner-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("forgejo_organization_runner.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_runner.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-orunner-renamed")),
					statecheck.CompareValuePairs(
						"forgejo_organization_runner.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_runner.test", tfjsonpath.New("organization_id")),
					sameToken.AddStateValue("forgejo_organization_runner.test", tfjsonpath.New("token")),
				},
			},
			// Point the runner registration token at a different organization
			{
				Config: config("tftest-orunner-renamed", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization_runner.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_runner.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-orunner-other")),
					statecheck.CompareValuePairs(
						"forgejo_organization_runner.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
				},
			},
		},
	})
}
