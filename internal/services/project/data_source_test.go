package project_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccProjectDataSource_basic(t *testing.T) {
	const name = "data.appwrite_project.test"
	projectID := fmt.Sprintf("tf-acc-test-ds-%d", time.Now().Unix())

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.OrganizationPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProjectConfig(projectID, "tf-acc-test-project-ds", os.Getenv("APPWRITE_TEST_REGION")) + `
data "appwrite_project" "test" {
  id = appwrite_project.test.id
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "id", projectID),
					resource.TestCheckResourceAttr(name, "name", "tf-acc-test-project-ds"),
					resource.TestCheckResourceAttrPair(name, "organization_id", "appwrite_project.test", "organization_id"),
					resource.TestCheckResourceAttrPair(name, "region", "appwrite_project.test", "region"),
					resource.TestCheckResourceAttrPair(name, "team_id", "appwrite_project.test", "team_id"),
					resource.TestCheckResourceAttrSet(name, "status"),
					resource.TestCheckResourceAttrSet(name, "created_at"),
				),
			},
		},
	})
}
