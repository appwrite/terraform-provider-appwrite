package proxy_test

import (
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProxyRuleDataSource_basic(t *testing.T) {
	domain := testDomain("tf-acc-test-ds")

	checks := func(name string) resource.TestCheckFunc {
		return resource.ComposeAggregateTestCheckFunc(
			resource.TestCheckResourceAttrPair(name, "id", "appwrite_proxy_rule.test", "id"),
			resource.TestCheckResourceAttr(name, "domain", domain),
			resource.TestCheckResourceAttr(name, "type", "api"),
			resource.TestCheckNoResourceAttr(name, "resource_id"),
			resource.TestCheckNoResourceAttr(name, "redirect_status_code"),
			resource.TestCheckResourceAttrPair(name, "status", "appwrite_proxy_rule.test", "status"),
			resource.TestCheckResourceAttrSet(name, "created_at"),
		)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProxyAPIRuleConfig(domain) + `
data "appwrite_proxy_rule" "by_id" {
  id = appwrite_proxy_rule.test.id
}

data "appwrite_proxy_rule" "by_domain" {
  domain = appwrite_proxy_rule.test.domain
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					checks("data.appwrite_proxy_rule.by_id"),
					checks("data.appwrite_proxy_rule.by_domain"),
				),
			},
			{
				Config: `
data "appwrite_proxy_rule" "test" {
  domain = "tf-acc-test-missing.invalid"
}
`,
				ExpectError: regexp.MustCompile(`No proxy rule for domain "tf-acc-test-missing.invalid"`),
			},
		},
	})
}
