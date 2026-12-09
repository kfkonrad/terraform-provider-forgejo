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
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccDeployKeyResource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"tls": {
				Source: "hashicorp/tls",
			},
		},
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: providerConfig + `
resource "tls_private_key" "test" {
	algorithm = "ED25519"
}
resource "forgejo_repository" "test" {
	name = "test_repo"
}
resource "forgejo_deploy_key" "test" {
	repository = forgejo_repository.test.full_name
	key        = trimspace(tls_private_key.test.public_key_openssh)
	title      = "tftest"
	read_only  = false
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("fingerprint"), knownvalue.StringRegexp(regexp.MustCompile("^SHA256:.{43}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key"), knownvalue.StringRegexp(regexp.MustCompile("^ssh-ed25519 .{68}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("read_only"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("title"), knownvalue.StringExact("tftest")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tfadmin/test_repo/keys/[0-9]+$"))),
				},
			},
			// Recreate and Read testing
			{
				Config: providerConfig + `
resource "tls_private_key" "test" {
	algorithm = "ED25519"
}
resource "forgejo_repository" "test" {
	name = "test_repo"
}
resource "forgejo_deploy_key" "test" {
	repository = forgejo_repository.test.full_name
	key        = trimspace(tls_private_key.test.public_key_openssh)
	title      = "tftest"
	read_only  = true
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("fingerprint"), knownvalue.StringRegexp(regexp.MustCompile("^SHA256:.{43}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key"), knownvalue.StringRegexp(regexp.MustCompile("^ssh-ed25519 .{68}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("read_only"), knownvalue.Bool(true)),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("title"), knownvalue.StringExact("tftest")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tfadmin/test_repo/keys/[0-9]+$"))),
				},
			},
			// Recreate and Read testing
			{
				Config: providerConfig + `
resource "tls_private_key" "test" {
	algorithm = "ED25519"
}
resource "forgejo_repository" "test" {
	name = "test_repo"
}
resource "forgejo_deploy_key" "test" {
	repository = forgejo_repository.test.full_name
	key        = trimspace(tls_private_key.test.public_key_openssh)
	title      = "tftest1"
	read_only  = false
}
`,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("created_at"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("fingerprint"), knownvalue.StringRegexp(regexp.MustCompile("^SHA256:.{43}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("key"), knownvalue.StringRegexp(regexp.MustCompile("^ssh-ed25519 .{68}$"))),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("read_only"), knownvalue.Bool(false)),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tfadmin/test_repo")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("title"), knownvalue.StringExact("tftest1")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tfadmin/test_repo/keys/[0-9]+$"))),
				},
			},
			// Delete testing automatically occurs in TestCase
		},
	})
}

// TestAccDeployKeyResource_parentRename verifies that the deploy key follows its repository through a rename of the
// repository and of its owner, and is replaced only when it is pointed at a
// different repository.
func TestAccDeployKeyResource_parentRename(t *testing.T) {
	sameID := statecheck.CompareValue(compare.ValuesSame())
	sameRepositoryID := statecheck.CompareValue(compare.ValuesSame())
	differentID := statecheck.CompareValue(compare.ValuesDiffer())

	config := func(orgName, repoName, childRepo string) string {
		return providerConfig + fmt.Sprintf(`
resource "tls_private_key" "test" {
	algorithm = "ED25519"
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
	name  = "tftest-dkey-other"
}
resource "forgejo_deploy_key" "test" {
	repository = forgejo_repository.%s.full_name
	key        = trimspace(tls_private_key.test.public_key_openssh)
	title      = "tftest"
	read_only  = true
}`, orgName, repoName, childRepo)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		ExternalProviders: map[string]resource.ExternalProvider{
			"tls": {
				Source: "hashicorp/tls",
			},
		},
		Steps: []resource.TestStep{
			// Create and Read testing
			{
				Config: config("tftest-dkey-org", "tftest-dkey-repo", "test"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-dkey-org/tftest-dkey-repo")),
					statecheck.CompareValuePairs(
						"forgejo_deploy_key.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.test", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tftest-dkey-org/tftest-dkey-repo/keys/[0-9]+$"))),
					sameID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("key_id")),
					sameRepositoryID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id")),
					differentID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("key_id")),
				},
			},
			// Rename the repository
			{
				Config: config("tftest-dkey-org", "tftest-dkey-renamed", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_deploy_key.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-dkey-org/tftest-dkey-renamed")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tftest-dkey-org/tftest-dkey-renamed/keys/[0-9]+$"))),
					sameID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("key_id")),
					sameRepositoryID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id")),
				},
			},
			// Rename the organization and the repository in one apply
			{
				Config: config("tftest-dkey-org-renamed", "tftest-dkey-repo", "test"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_deploy_key.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-dkey-org-renamed/tftest-dkey-repo")),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tftest-dkey-org-renamed/tftest-dkey-repo/keys/[0-9]+$"))),
					sameID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("key_id")),
					sameRepositoryID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("repository_id")),
				},
			},
			// Point the deploy key at a different repository
			{
				Config: config("tftest-dkey-org-renamed", "tftest-dkey-repo", "other"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("forgejo_deploy_key.test", plancheck.ResourceActionReplace),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("repository"), knownvalue.StringExact("tftest-dkey-org-renamed/tftest-dkey-other")),
					statecheck.CompareValuePairs(
						"forgejo_deploy_key.test", tfjsonpath.New("repository_id"),
						"forgejo_repository.other", tfjsonpath.New("id"),
						compare.ValuesSame(),
					),
					statecheck.ExpectKnownValue("forgejo_deploy_key.test", tfjsonpath.New("url"), knownvalue.StringRegexp(regexp.MustCompile("^http://localhost:3000/api/v1/repos/tftest-dkey-org-renamed/tftest-dkey-other/keys/[0-9]+$"))),
					differentID.AddStateValue("forgejo_deploy_key.test", tfjsonpath.New("key_id")),
				},
			},
		},
	})
}
