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

func TestAccOrganizationActionSecretResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test_org"
}
resource "forgejo_organization_action_secret" "test" {
	organization = forgejo_organization.test.name
	name         = "my_secret"
	data         = "my_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("test_org")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_secret")),
					statecheck.ExpectSensitiveValue("forgejo_organization_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Recreate and Read testing
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test_org"
}
resource "forgejo_organization_action_secret" "test" {
	organization = forgejo_organization.test.name
	name         = "my_new_secret"
	data         = "my_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("test_org")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_new_secret")),
					statecheck.ExpectSensitiveValue("forgejo_organization_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Update and Read testing
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test_org"
}
resource "forgejo_organization_action_secret" "test" {
	organization = forgejo_organization.test.name
	name         = "my_new_secret"
	data         = "my_new_secret_value"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("test_org")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("name"), knownvalue.StringExact("my_new_secret")),
					statecheck.ExpectSensitiveValue("forgejo_organization_action_secret.test", tfjsonpath.New("data")),
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccOrganizationActionSecretResource_parentRename verifies that the secret follows its
// organization through a rename, and is replaced only when it is pointed at a
// different organization.
func TestAccOrganizationActionSecretResource_parentRename(t *testing.T) {
	sameCreatedAt := statecheck.CompareValue(compare.ValuesSame())
	sameOrganizationID := statecheck.CompareValue(compare.ValuesSame())

	config := func(orgName, childOrg string) string {
		return providerConfig + fmt.Sprintf(`
resource "forgejo_organization" "test" {
	name = %q
}
resource "forgejo_organization" "other" {
	name = "tftest-osecret-other"
}
resource "forgejo_organization_action_secret" "test" {
	organization = forgejo_organization.%s.name
	name         = "tftest_secret"
	data         = "tftest_value"
}`, orgName, childOrg)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-osecret-org", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-osecret-org")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_secret.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization_id")),
					sameCreatedAt.AddStateValue("forgejo_organization_action_secret.test", tfjsonpath.New("created_at")),
				},
			},
			// Rename the organization
			{
				Config: config("tftest-osecret-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("forgejo_organization_action_secret.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-osecret-renamed")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_secret.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameOrganizationID.AddStateValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization_id")),
					sameCreatedAt.AddStateValue("forgejo_organization_action_secret.test", tfjsonpath.New("created_at")),
				},
			},
			// Point the secret at a different organization
			{
				Config: config("tftest-osecret-renamed", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_organization_action_secret.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_organization_action_secret.test", tfjsonpath.New("organization"), knownvalue.StringExact("tftest-osecret-other")),
					statecheck.CompareValuePairs(
						"forgejo_organization_action_secret.test", tfjsonpath.New("organization_id"),
						"forgejo_organization.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
				},
			},
		},
	})
}
