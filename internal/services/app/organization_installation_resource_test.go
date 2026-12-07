package app_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// An organization installs apps registered on the console, which no provider
// resource creates, so the test needs an existing, enabled console app that
// the organization has not installed yet. It also needs an organization key
// with the organization.installations scopes, which only Appwrite Cloud
// issues. It stays off unless APPWRITE_CLOUD_TESTS, APPWRITE_ORGANIZATION_ID
// and APPWRITE_TEST_CONSOLE_APP_ID are set.
func TestAccOrganizationInstallationResource_basic(t *testing.T) {
	const name = "appwrite_organization_installation.test"
	appID := os.Getenv("APPWRITE_TEST_CONSOLE_APP_ID")

	config := func(details string) string {
		return fmt.Sprintf(`
resource "appwrite_organization_installation" "test" {
  app_id = %q
  %s
}
`, appID, details)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck: func() {
			acceptance.CloudPreCheck(t)
			acceptance.OrganizationPreCheck(t)
			if appID == "" {
				t.Skip("APPWRITE_TEST_CONSOLE_APP_ID must be set to a console app the organization can install")
			}
		},
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttr(name, "app_id", appID),
					resource.TestCheckResourceAttrSet(name, "organization_id"),
					resource.TestCheckNoResourceAttr(name, "authorization_details"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config(`authorization_details = jsonencode([{ type = "project", identifiers = ["*"] }])`),
				Check: resource.TestCheckResourceAttr(name, "authorization_details",
					`[{"identifiers":["*"],"type":"project"}]`),
			},
			{
				Config: config(""),
				Check:  resource.TestCheckNoResourceAttr(name, "authorization_details"),
			},
		},
	})
}
