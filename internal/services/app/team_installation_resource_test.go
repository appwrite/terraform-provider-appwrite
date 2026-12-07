package app_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Apps are served only by Appwrite Cloud. This test stays off unless
// APPWRITE_CLOUD_TESTS is set.
func TestAccAuthTeamInstallationResource_basic(t *testing.T) {
	const name = "appwrite_auth_team_installation.test"

	config := func(details string) string {
		return fmt.Sprintf(`
resource "appwrite_auth_team" "test" {
  name = "tf-acc-test-installation"
}

resource "appwrite_app" "test" {
  name          = "tf-acc-test-installed-app"
  redirect_uris = ["https://example.com/callback"]
}

resource "appwrite_auth_team_installation" "test" {
  team_id = appwrite_auth_team.test.id
  app_id  = appwrite_app.test.id
  %s
}
`, details)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config(`authorization_details = jsonencode([{ scope = "all" }])`),
				ExpectError: regexp.MustCompile(`non-empty string "type"`),
			},
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttrPair(name, "team_id", "appwrite_auth_team.test", "id"),
					resource.TestCheckResourceAttrPair(name, "app_id", "appwrite_app.test", "id"),
					resource.TestCheckNoResourceAttr(name, "authorization_details"),
					resource.TestCheckResourceAttr(name, "scopes.#", "0"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateIdFunc: importID(name, "team_id", "id"),
				ImportStateVerify: true,
			},
			{
				// Updated in place; the key order differs from what the server
				// returns, which must not show as a diff.
				Config: config(`authorization_details = jsonencode([{ type = "workspace", ids = ["a", "b"] }])`),
				Check: resource.TestCheckResourceAttr(name, "authorization_details",
					`[{"ids":["a","b"],"type":"workspace"}]`),
			},
			{
				// Removing the argument clears the details on the server.
				Config: config(""),
				Check:  resource.TestCheckNoResourceAttr(name, "authorization_details"),
			},
		},
	})
}
