package project_test

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
)

const projectLabels = "appwrite_project_labels.test"

// TestAccProjectLabels sets, changes and empties the project's labels. The
// destroy check confirms destroy leaves none.
func TestAccProjectLabels(t *testing.T) {
	config := func(labels string) string {
		return fmt.Sprintf(`
resource "appwrite_project_labels" "test" {
  labels = %s
}
`, labels)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(`["tfacctest", "production"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectLabels, "id", os.Getenv("APPWRITE_PROJECT_ID")),
					resource.TestCheckResourceAttr(projectLabels, "labels.#", "2"),
					resource.TestCheckTypeSetElemAttr(projectLabels, "labels.*", "tfacctest"),
					checkProjectLabelsOnServer(t, "production", "tfacctest"),
				),
			},
			{
				ResourceName:      projectLabels,
				ImportState:       true,
				ImportStateId:     os.Getenv("APPWRITE_PROJECT_ID"),
				ImportStateVerify: true,
			},
			{
				Config: config(`["tfacctest"]`),
				Check:  checkProjectLabelsOnServer(t, "tfacctest"),
			},
			{
				Config: config(`[]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectLabels, "labels.#", "0"),
					checkProjectLabelsOnServer(t),
				),
			},
		},
	})
}

func checkProjectLabelsOnServer(t *testing.T, want ...string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		project, err := appwrite.NewProject(acceptance.ProjectClient(t)).Get()
		if err != nil {
			return err
		}
		got := append([]string(nil), project.Labels...)
		sort.Strings(got)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			return fmt.Errorf("labels are %v on the server, want %v", got, want)
		}
		return nil
	}
}
