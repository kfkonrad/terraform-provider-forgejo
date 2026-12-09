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

func TestAccRepositoryLabelResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - basic label
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_label_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository  = forgejo_repository.test.full_name
	name        = "bug"
	color       = "d73a4a"
	description = "Something isn't working"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_label_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("name"), knownvalue.StringExact("bug")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("color"), knownvalue.StringExact("d73a4a")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("description"), knownvalue.StringExact("Something isn't working")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("exclusive"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("is_archived"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("url"), knownvalue.NotNull()),
				},
			},
			// Import testing
			{
				ResourceName: "forgejo_repository_label.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_label.test"]
					owner := rs.Primary.Attributes["owner"]
					id := rs.Primary.Attributes["id"]

					return fmt.Sprintf("%s:%s:%s", owner, "test_label_repo", id), nil
				},
				ImportStateVerify: true,
			},
			// Update testing - change color and description
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_label_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository  = forgejo_repository.test.full_name
	name        = "bug"
	color       = "cc0000"
	description = "Confirmed bug"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("color"), knownvalue.StringExact("cc0000")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("description"), knownvalue.StringExact("Confirmed bug")),
				},
			},
			// Update testing - make the label exclusive and archive it
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_label_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository  = forgejo_repository.test.full_name
	name        = "kind/bug"
	color       = "cc0000"
	description = "Confirmed bug"
	exclusive   = true
	is_archived = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("name"), knownvalue.StringExact("kind/bug")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("exclusive"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("is_archived"), knownvalue.Bool(true)),
				},
			},
			// Update testing - revert exclusive and unarchive
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_label_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository  = forgejo_repository.test.full_name
	name        = "kind/bug"
	color       = "cc0000"
	description = "Confirmed bug"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("exclusive"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("is_archived"), knownvalue.Bool(false)),
				},
			},
		},
	})
}

func TestAccRepositoryLabelResource_ExclusiveArchivedOnCreate(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name      = "test_label_exclusive_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository  = forgejo_repository.test.full_name
	name        = "priority/high"
	color       = "b60205"
	exclusive   = true
	is_archived = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("exclusive"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("is_archived"), knownvalue.Bool(true)),
				},
			},
			{
				ResourceName: "forgejo_repository_label.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_label.test"]

					return fmt.Sprintf("%s:%s:%s", rs.Primary.Attributes["owner"], "test_label_exclusive_repo", rs.Primary.Attributes["id"]), nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccRepositoryLabelResource_OrganizationRepository(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test-label-org"
}
resource "forgejo_repository" "test" {
	owner     = forgejo_organization.test.name
	name      = "test_repo"
	auto_init = true
}
resource "forgejo_repository_label" "test" {
	repository = forgejo_repository.test.full_name
	name       = "enhancement"
	color      = "a2eeef"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("test-label-org/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("owner"), knownvalue.StringExact("test-label-org")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("name"), knownvalue.StringExact("enhancement")),
				},
			},
		},
	})
}

// TestAccRepositoryLabelResource_parentRename verifies that the label follows
// its repository through a rename of the repository and of its owner, and is
// replaced only when it is pointed at a different repository.
func TestAccRepositoryLabelResource_parentRename(t *testing.T) {
	sameID := statecheck.CompareValue(compare.ValuesSame())
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())
	differentID := statecheck.CompareValue(compare.ValuesDiffer())

	config := func(orgName, repoName, labelRepo string) string {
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
	name  = "tftest-label-other"
}
resource "forgejo_repository_label" "test" {
	repository = forgejo_repository.%s.full_name
	name       = "tftest"
	color      = "d73a4a"
}`, orgName, repoName, labelRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-label-org", "tftest-label-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-label-org/tftest-label-repo")),
					statecheck.CompareValuePairs(
						"forgejo_repository_label.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("repository_id")),
					differentID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-label-org", "tftest-label-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_label.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-label-org/tftest-label-renamed")),
					sameID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-label-org-renamed", "tftest-label-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_label.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-label-org-renamed/tftest-label-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-label-org-renamed")),
					sameID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the label at a different repository
			{
				Config: config("tftest-label-org-renamed", "tftest-label-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_label.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_label.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-label-org-renamed/tftest-label-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_label.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					differentID.AddStateValue("forgejo_repository_label.test", tfjsonpath.New("id")),
				},
			},
		},
	})
}
