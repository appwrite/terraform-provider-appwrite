package waf_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
)

// The rule only matches a documentation address (see testNetIP), so it never
// limits the provider's own requests.
func TestAccWAFRuleDataSource_basic(t *testing.T) {
	const name = "data.appwrite_waf_rule.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_waf_rule" "test_ds" {
  type        = "rateLimit"
  name        = "tf-acc-test-waf-ds"
  description = "Limits a documentation address"
  limit       = 100
  interval    = 60
  conditions  = [` + testNetIP + `]
}

data "appwrite_waf_rule" "test" {
  id = appwrite_waf_rule.test_ds.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(name, "id", "appwrite_waf_rule.test_ds", "id"),
					resource.TestCheckResourceAttr(name, "type", "rateLimit"),
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-waf-ds"),
					resource.TestCheckResourceAttr(name, "description", "Limits a documentation address"),
					resource.TestCheckResourceAttr(name, "resource_type", "api"),
					resource.TestCheckNoResourceAttr(name, "resource_id"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "conditions.#", "1"),
					resource.TestCheckResourceAttr(name, "limit", "100"),
					resource.TestCheckResourceAttr(name, "interval", "60"),
					resource.TestCheckResourceAttr(name, "key", "ip"),
					resource.TestCheckResourceAttr(name, "strategy", "fixedWindow"),
					resource.TestCheckNoResourceAttr(name, "max_bucket_size"),
					resource.TestCheckNoResourceAttr(name, "difficulty"),
					resource.TestCheckNoResourceAttr(name, "location"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
				),
			},
		},
	})
}

// A password challenge reports its attempt limits, never its password.
func TestAccWAFRuleDataSource_passwordChallenge(t *testing.T) {
	const name = "data.appwrite_waf_rule.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccPasswordChallengeConfig(`challenge_type    = "password"
  password          = "tf-acc-test-password"
  attempts          = 4
  attempts_interval = 120`) + `
data "appwrite_waf_rule" "test" {
  id = appwrite_waf_rule.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "type", "challenge"),
					resource.TestCheckResourceAttr(name, "challenge_type", "password"),
					resource.TestCheckResourceAttr(name, "resource_type", "sites"),
					resource.TestCheckResourceAttrPair(name, "resource_id", "appwrite_site.test", "id"),
					resource.TestCheckResourceAttr(name, "attempts", "4"),
					resource.TestCheckResourceAttr(name, "attempts_interval", "120"),
					resource.TestCheckNoResourceAttr(name, "difficulty"),
					resource.TestCheckNoResourceAttr(name, "password"),
				),
			},
		},
	})
}
