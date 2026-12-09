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

func TestAccRepositoryWebhookResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - basic webhook
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
	events {
		push         = true
		pull_request = true
	}
	active     = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_webhook_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("gitea")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("url"), knownvalue.StringExact("http://example.com/webhook")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("content_type"), knownvalue.StringExact("json")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("pull_request"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("issues"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("active"), knownvalue.Bool(true)),
				},
			},
			// Update testing - change events and active status
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
	events {
		push         = true
		pull_request = true
		issues       = true
	}
	active        = false
	branch_filter = "main/*"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("pull_request"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("issues"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("active"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("branch_filter"), knownvalue.StringExact("main/*")),
				},
			},
			// Update testing - add secret and authorization header
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository           = forgejo_repository.test.full_name
	type                 = "gitea"
	url                  = "http://example.com/webhook"
	events {
		push         = true
		pull_request = true
		issues       = true
	}
	active               = true
	secret               = "mysecret123"
	authorization_header = "Bearer token123"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("active"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("branch_filter"), knownvalue.Null()),
				},
			},
			// Import testing
			{
				ResourceName: "forgejo_repository_webhook.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_webhook.test"]
					webhookID := rs.Primary.Attributes["id"]
					owner := rs.Primary.Attributes["owner"]

					// Parse repository to get owner/repo format
					return fmt.Sprintf("%s:%s:%s", owner, "test_webhook_repo", webhookID), nil
				},
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "authorization_header"}, // Sensitive fields
			},
		},
	})
}

func TestAccRepositoryWebhookResource_Slack(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - Slack webhook with config
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_slack_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "slack"
	url        = "https://hooks.slack.com/services/T00000000/B00000000/XXXXXXXXXXXXXXXXXXXXXXXX"
	events {
		push         = true
		pull_request = true
	}
	active     = true
	config = {
		channel = "#general"
		username = "forgejo-bot"
		icon_url = "https://example.com/icon.png"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_slack_webhook_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("owner"), knownvalue.StringExact("tfadmin")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("slack")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("url"), knownvalue.StringExact("https://hooks.slack.com/services/T00000000/B00000000/XXXXXXXXXXXXXXXXXXXXXXXX")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("pull_request"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("active"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("config"), knownvalue.NotNull()),
				},
			},
		},
	})
}

func TestAccRepositoryWebhookResource_Discord(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - Discord webhook
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_discord_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "discord"
	url        = "https://discord.com/api/webhooks/1234567890/ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	events {
		push = true
	}
	active       = true
	content_type = "json"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("discord")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("content_type"), knownvalue.StringExact("json")),
				},
			},
		},
	})
}

func TestAccRepositoryWebhookResource_FormContentType(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - Form content type
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_form_webhook_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository    = forgejo_repository.test.full_name
	type          = "forgejo"
	url           = "http://example.com/webhook"
	events {
		push = true
	}
	active        = true
	content_type  = "form"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("forgejo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("content_type"), knownvalue.StringExact("form")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
				},
			},
		},
	})
}

func TestAccRepositoryWebhookResource_OrganizationRepository(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing - Organization repository
			{
				Config: providerConfig + `
resource "forgejo_organization" "test" {
	name = "test-webhook-org"
}
resource "forgejo_repository" "test" {
	owner = forgejo_organization.test.name
	name  = "test_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
	events {
		push         = true
		pull_request = true
	}
	active     = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("test-webhook-org/test_repo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("owner"), knownvalue.StringExact("test-webhook-org")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("gitea")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("push"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events").AtMapKey("pull_request"), knownvalue.Bool(true)),
				},
			},
			// Import testing for organization repository
			{
				ResourceName: "forgejo_repository_webhook.test",
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources["forgejo_repository_webhook.test"]
					webhookID := rs.Primary.Attributes["id"]
					owner := rs.Primary.Attributes["owner"]

					// Parse repository to get owner/repo format
					return fmt.Sprintf("%s:%s:%s", owner, "test_repo", webhookID), nil
				},
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret", "authorization_header"}, // Sensitive fields
			},
		},
	})
}

func TestAccRepositoryWebhookResource_DefaultEvents(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create without specifying events block (all default to false, API creates with no events)
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_default_events_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("events"), knownvalue.Null()),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("active"), knownvalue.Bool(true)), // Default active
				},
			},
		},
	})
}

func TestAccRepositoryWebhookResource_TypeRequiresReplace(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create with gitea type
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_replace_type_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
	events {
		push = true
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("gitea")),
				},
			},
			// Change type to slack - should force replacement
			{
				Config: providerConfig + `
resource "forgejo_repository" "test" {
	name = "test_replace_type_repo"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.test.full_name
	type       = "slack"
	url        = "http://example.com/webhook"
	events {
		push = true
	}
	config = {
		channel = "#general"
	}
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("type"), knownvalue.StringExact("slack")),
				},
				// type has RequiresReplace(), so changing it destroys and recreates the resource
			},
		},
	})
}

// TestAccRepositoryWebhookResource_parentRename verifies that the webhook follows
// its repository through a rename of the repository and of its owner, and is
// replaced only when it is pointed at a different repository.
func TestAccRepositoryWebhookResource_parentRename(t *testing.T) {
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
	name  = "tftest-hook-other"
}
resource "forgejo_repository_webhook" "test" {
	repository = forgejo_repository.%s.full_name
	type       = "gitea"
	url        = "http://example.com/webhook"
	events {
		push = true
	}
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-hook-org", "tftest-hook-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-hook-org/tftest-hook-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-hook-org")),
					statecheck.CompareValuePairs(
						"forgejo_repository_webhook.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					sameID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("repository_id")),
					differentID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-hook-org", "tftest-hook-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_webhook.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-hook-org/tftest-hook-renamed")),
					sameID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-hook-org-renamed", "tftest-hook-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_webhook.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-hook-org-renamed/tftest-hook-repo")),
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("owner"), knownvalue.StringExact("tftest-hook-org-renamed")),
					sameID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("id")),
					sameRepositoryID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the webhook at a different repository
			{
				Config: config("tftest-hook-org-renamed", "tftest-hook-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_repository_webhook.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_repository_webhook.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-hook-org-renamed/tftest-hook-other")),
					statecheck.CompareValuePairs(
						"forgejo_repository_webhook.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					differentID.AddStateValue("forgejo_repository_webhook.test", tfjsonpath.New("id")),
				},
			},
		},
	})
}
