package escalation_test

import (
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Escalations belong to an organization and need an organization API key,
// which self-hosted Appwrite does not issue. This test stays off unless
// APPWRITE_CLOUD_TESTS and APPWRITE_ORGANIZATION_ID are set.
func TestAccEscalationDataSource_basic(t *testing.T) {
	const name = "data.appwrite_escalation.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck: func() {
			acceptance.CloudPreCheck(t)
			acceptance.OrganizationPreCheck(t)
		},
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_escalation" "test_ds" {
  name   = "tf-acc-test-escalation-ds"
  repeat = 1

  steps = [
    { roles = ["owner"] },
    { delay = 900, roles = ["developer"] },
  ]
}

data "appwrite_escalation" "test" {
  id = appwrite_escalation.test_ds.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(name, "id", "appwrite_escalation.test_ds", "id"),
					resource.TestCheckResourceAttrPair(name, "organization_id", "appwrite_escalation.test_ds", "organization_id"),
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-escalation-ds"),
					resource.TestCheckResourceAttr(name, "repeat", "1"),
					resource.TestCheckResourceAttr(name, "steps.#", "2"),
					resource.TestCheckResourceAttr(name, "steps.0.roles.0", "owner"),
					resource.TestCheckResourceAttr(name, "steps.1.delay", "900"),
					resource.TestCheckResourceAttr(name, "steps.1.user_ids.#", "0"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
				),
			},
		},
	})
}
