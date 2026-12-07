package monitor_test

import (
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Probe monitors are served only by Appwrite Cloud. This test stays off
// unless APPWRITE_CLOUD_TESTS is set.
func TestAccMonitorDataSource_basic(t *testing.T) {
	const name = "data.appwrite_monitor.test"

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_monitor" "test_ds" {
  type = "http"
  name = "tf-acc-test-monitor-ds"
  url  = "https://example.com"

  headers = {
    Authorization = "Bearer tf-acc-test"
  }
}

data "appwrite_monitor" "test" {
  id = appwrite_monitor.test_ds.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair(name, "id", "appwrite_monitor.test_ds", "id"),
					resource.TestCheckResourceAttr(name, "type", "http"),
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-monitor-ds"),
					resource.TestCheckResourceAttr(name, "url", "https://example.com"),
					resource.TestCheckResourceAttr(name, "method", "GET"),
					resource.TestCheckResourceAttr(name, "severity", "warning"),
					resource.TestCheckResourceAttr(name, "notify.0", "owner"),
					resource.TestCheckResourceAttrPair(name, "interval", "appwrite_monitor.test_ds", "interval"),
					resource.TestCheckResourceAttrSet(name, "status"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
					resource.TestCheckNoResourceAttr(name, "headers"),
					resource.TestCheckNoResourceAttr(name, "host"),
					resource.TestCheckNoResourceAttr(name, "window"),
				),
			},
		},
	})
}
