package app_test

import (
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Apps are served only by Appwrite Cloud; self-hosted Appwrite has no Apps
// API. This test stays off unless APPWRITE_CLOUD_TESTS is set.
//
// installation_scopes is left out: the project's OAuth2 server decides which
// scopes an app may ask for, and a test project allows none until configured.
func TestAccAppResource_basic(t *testing.T) {
	const name = "appwrite_app.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_app" "test" {
  name          = "tf-acc-test-app"
  redirect_uris = ["https://example.com/callback"]
  labels        = ["official"]
}
`,
				ExpectError: regexp.MustCompile(`value must be none of`),
			},
			{
				Config: `
resource "appwrite_app" "test" {
  name          = "tf-acc-test-app"
  redirect_uris = ["https://example.com/callback"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttr(name, "type", "confidential"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "device_flow", "false"),
					resource.TestCheckResourceAttr(name, "redirect_uris.#", "1"),
					resource.TestCheckResourceAttr(name, "redirect_uris.0", "https://example.com/callback"),
					resource.TestCheckResourceAttr(name, "post_logout_redirect_uris.#", "0"),
					resource.TestCheckResourceAttr(name, "description", ""),
					resource.TestCheckResourceAttr(name, "labels.#", "0"),
					resource.TestCheckResourceAttr(name, "installation_scopes.#", "0"),
					resource.TestCheckResourceAttr(name, "installation_redirect_url", ""),
					resource.TestCheckNoResourceAttr(name, "team_id"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: `
resource "appwrite_auth_team" "test" {
  name = "tf-acc-test-app-owner"
}

resource "appwrite_app" "test" {
  name                      = "tf-acc-test-app-updated"
  type                      = "public"
  device_flow               = true
  redirect_uris             = ["https://example.com/callback", "com.example.app:/oauth"]
  post_logout_redirect_uris = ["https://example.com/logged-out"]
  description               = "Signs in to the example app."
  tagline                   = "Example"
  client_uri                = "https://example.com"
  privacy_policy_url        = "https://example.com/privacy"
  contacts                  = ["security@example.com"]
  tags                      = ["example"]
  labels                    = ["internal", "terraform"]
  team_id                   = appwrite_auth_team.test.id
  installation_redirect_url = "https://example.com/installed"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-app-updated"),
					resource.TestCheckResourceAttr(name, "type", "public"),
					resource.TestCheckResourceAttr(name, "device_flow", "true"),
					resource.TestCheckResourceAttr(name, "redirect_uris.#", "2"),
					resource.TestCheckResourceAttr(name, "redirect_uris.1", "com.example.app:/oauth"),
					resource.TestCheckResourceAttr(name, "post_logout_redirect_uris.0", "https://example.com/logged-out"),
					resource.TestCheckResourceAttr(name, "contacts.0", "security@example.com"),
					resource.TestCheckResourceAttr(name, "labels.#", "2"),
					resource.TestCheckTypeSetElemAttr(name, "labels.*", "terraform"),
					resource.TestCheckResourceAttrPair(name, "team_id", "appwrite_auth_team.test", "id"),
					resource.TestCheckResourceAttr(name, "installation_redirect_url", "https://example.com/installed"),
				),
			},
			{
				// Leaving the optional arguments out puts each back to its
				// default. The team stays: Appwrite cannot take an app away
				// from its team.
				Config: `
resource "appwrite_auth_team" "test" {
  name = "tf-acc-test-app-owner"
}

resource "appwrite_app" "test" {
  name          = "tf-acc-test-app"
  redirect_uris = ["https://example.com/callback"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "type", "confidential"),
					resource.TestCheckResourceAttr(name, "device_flow", "false"),
					resource.TestCheckResourceAttr(name, "redirect_uris.#", "1"),
					resource.TestCheckResourceAttr(name, "post_logout_redirect_uris.#", "0"),
					resource.TestCheckResourceAttr(name, "description", ""),
					resource.TestCheckResourceAttr(name, "contacts.#", "0"),
					resource.TestCheckResourceAttr(name, "labels.#", "0"),
					resource.TestCheckResourceAttr(name, "installation_redirect_url", ""),
					resource.TestCheckResourceAttrPair(name, "team_id", "appwrite_auth_team.test", "id"),
				),
			},
		},
	})
}
