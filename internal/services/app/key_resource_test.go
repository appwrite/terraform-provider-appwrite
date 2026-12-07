package app_test

import (
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Apps are served only by Appwrite Cloud. This test stays off unless
// APPWRITE_CLOUD_TESTS is set.
func TestAccAppKeyResource_basic(t *testing.T) {
	const name = "appwrite_app_key.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				// Unlike a client secret, a public app may have keys: they
				// authenticate its backend, not its users.
				Config: `
resource "appwrite_app" "test" {
  name          = "tf-acc-test-app-key"
  type          = "public"
  redirect_uris = ["https://example.com/callback"]
}

resource "appwrite_app_key" "test" {
  app_id = appwrite_app.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttrPair(name, "app_id", "appwrite_app.test", "id"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
					checkHintEndsSecret(name),
				),
			},
			{
				// The test key holds apps.write, so the read route returns the
				// secret and an import recovers it.
				ResourceName:      name,
				ImportState:       true,
				ImportStateIdFunc: importID(name, "app_id", "id"),
				ImportStateVerify: true,
			},
		},
	})
}
