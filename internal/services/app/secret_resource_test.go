package app_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Apps are served only by Appwrite Cloud. This test stays off unless
// APPWRITE_CLOUD_TESTS is set.
func TestAccAppSecretResource_basic(t *testing.T) {
	const name = "appwrite_app_secret.test"

	config := func(appType string) string {
		return fmt.Sprintf(`
resource "appwrite_app" "test" {
  name          = "tf-acc-test-app-secret"
  type          = %q
  redirect_uris = ["https://example.com/callback"]
}

resource "appwrite_app_secret" "test" {
  app_id = appwrite_app.test.id
}
`, appType)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      config("public"),
				ExpectError: regexp.MustCompile(`Public applications cannot have client secrets`),
			},
			{
				Config: config("confidential"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(name, "id"),
					resource.TestCheckResourceAttrPair(name, "app_id", "appwrite_app.test", "id"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
					checkHintEndsSecret(name),
				),
			},
			{
				// The secret is shown only once, so an import cannot recover it.
				ResourceName:            name,
				ImportState:             true,
				ImportStateIdFunc:       importID(name, "app_id", "id"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret"},
			},
		},
	})
}

// checkHintEndsSecret checks that state holds the plaintext secret, which the
// server's hint is the end of.
func checkHintEndsSecret(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not found in state", name)
		}
		secret, hint := rs.Primary.Attributes["secret"], rs.Primary.Attributes["hint"]
		if secret == "" || hint == "" || !strings.HasSuffix(secret, hint) {
			return fmt.Errorf("want a secret ending in its hint, got a %d-character secret and hint %q", len(secret), hint)
		}
		return nil
	}
}

// importID builds an import ID by joining the named attributes with slashes.
func importID(name string, attributes ...string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("%s not found in state", name)
		}
		parts := make([]string, 0, len(attributes))
		for _, attribute := range attributes {
			parts = append(parts, rs.Primary.Attributes[attribute])
		}
		return strings.Join(parts, "/"), nil
	}
}
