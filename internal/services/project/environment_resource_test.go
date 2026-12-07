package project_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
)

const projectEnvironment = "appwrite_project_environment.test"

// TestAccProjectEnvironment creates an empty environment, renames it, and
// imports it. Environments need a Pro plan or higher. Nothing is copied, so
// the test does not wait on, or race, a copy of the project.
func TestAccProjectEnvironment(t *testing.T) {
	// id.Unique is hexadecimal, so lowercase and within the 36 characters
	// an environment ID allows.
	environmentID := "tf-acc-test-" + id.Unique()
	config := func(name string) string {
		return fmt.Sprintf(`
resource "appwrite_project_environment" "test" {
  id   = %q
  name = %q
}
`, environmentID, name)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config("tf-acc-test staging"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectEnvironment, "id", environmentID),
					resource.TestCheckResourceAttr(projectEnvironment, "project_id", os.Getenv("APPWRITE_PROJECT_ID")),
					resource.TestCheckResourceAttrSet(projectEnvironment, "created_at"),
					checkEnvironmentName(t, environmentID, "tf-acc-test staging"),
				),
			},
			{
				ResourceName:      projectEnvironment,
				ImportState:       true,
				ImportStateId:     environmentID,
				ImportStateVerify: true,
			},
			{
				Config: config("tf-acc-test staging renamed"),
				Check:  checkEnvironmentName(t, environmentID, "tf-acc-test staging renamed"),
			},
		},
	})
}

func checkEnvironmentName(t *testing.T, environmentID, want string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		environment, err := appwrite.NewProject(acceptance.ProjectClient(t)).GetEnvironment(environmentID)
		if err != nil {
			return err
		}
		if environment.Name != want {
			return fmt.Errorf("environment %s is named %q on the server, want %q", environmentID, environment.Name, want)
		}
		return nil
	}
}
