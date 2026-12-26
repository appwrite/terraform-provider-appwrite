package site_test

import (
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccSiteDomainDataSource_basic(t *testing.T) {
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.BuildPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_site" "deploy_test" {
  name          = "Domain Test Site"
  framework     = "other"
  build_runtime = "node-22"
}

resource "appwrite_site_deployment" "test" {
  site_id        = appwrite_site.deploy_test.id
  source_type    = "template"
  repository     = "templates-for-sites"
  owner          = "appwrite"
  root_directory = "starter"
  type           = "branch"
  reference      = "main"
  activate       = true
  wait_for_ready = true
}

data "appwrite_site_domain" "test" {
  site_id = appwrite_site.deploy_test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.appwrite_site_domain.test", "domain"),
					resource.TestCheckResourceAttrPair("data.appwrite_site_domain.test", "site_id", "appwrite_site.deploy_test", "id"),
					resource.TestCheckResourceAttrPair("data.appwrite_site_domain.test", "deployment_id", "appwrite_site_deployment.test", "id"),
					resource.TestCheckResourceAttr("data.appwrite_site_domain.test", "status", "verified"),
				),
			},
		},
	})
}
