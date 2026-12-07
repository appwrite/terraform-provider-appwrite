package analytics_test

import (
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The analytics API is served only by Appwrite Cloud. This test stays off
// unless APPWRITE_CLOUD_TESTS is set.
func TestAccAnalyticsPropertyDataSource_basic(t *testing.T) {
	const name = "data.appwrite_analytics_property.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_analytics_property" "test_ds" {
  name            = "tf-acc-test-property-ds"
  domain          = "example.com"
  allowed_origins = ["https://example.com"]
  identify_users  = true
}

data "appwrite_analytics_property" "test" {
  id = appwrite_analytics_property.test_ds.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(name, "id", "appwrite_analytics_property.test_ds", "id"),
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-property-ds"),
					resource.TestCheckResourceAttr(name, "type", "web"),
					resource.TestCheckResourceAttr(name, "domain", "example.com"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "identify_users", "true"),
					resource.TestCheckResourceAttr(name, "allowed_origins.#", "1"),
					resource.TestCheckResourceAttr(name, "allowed_origins.0", "https://example.com"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
				),
			},
		},
	})
}
