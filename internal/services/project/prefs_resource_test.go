package project_test

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
)

const projectPrefs = "appwrite_project_prefs.test"

// TestAccProjectPrefs sets the project's preferences, replaces them, and
// empties them. The destroy check confirms destroy leaves none.
func TestAccProjectPrefs(t *testing.T) {
	config := func(prefs string) string {
		return fmt.Sprintf(`
resource "appwrite_project_prefs" "test" {
  prefs = jsonencode(%s)
}
`, prefs)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		// The prefs route arrived in Appwrite 2.7.0.
		PreCheck:                 func() { acceptance.ServerVersionPreCheck(t, "2.7.0") },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(`{ theme = "dark", limits = { max = 2.0 }, tags = ["a", "b"] }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectPrefs, "id", os.Getenv("APPWRITE_PROJECT_ID")),
					checkProjectPrefsOnServer(t, map[string]any{
						"theme": "dark", "limits": map[string]any{"max": 2.0}, "tags": []any{"a", "b"},
					}),
				),
			},
			{
				ResourceName:      projectPrefs,
				ImportState:       true,
				ImportStateId:     os.Getenv("APPWRITE_PROJECT_ID"),
				ImportStateVerify: true,
			},
			{
				Config: config(`{ theme = "light" }`),
				Check:  checkProjectPrefsOnServer(t, map[string]any{"theme": "light"}),
			},
			// Sent as an empty array, which is the only empty value the
			// route accepts.
			{
				Config: config(`{}`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectPrefs, "prefs", "{}"),
					checkProjectPrefsOnServer(t, map[string]any{}),
				),
			},
		},
	})
}

func checkProjectPrefsOnServer(t *testing.T, want map[string]any) resource.TestCheckFunc {
	return func(*terraform.State) error {
		prefs, err := appwrite.NewProject(acceptance.ProjectClient(t)).GetPrefs()
		if err != nil {
			return err
		}
		var raw json.RawMessage
		if err := prefs.Decode(&raw); err != nil {
			return err
		}
		got := map[string]any{}
		if string(raw) != "[]" {
			if err := json.Unmarshal(raw, &got); err != nil {
				return err
			}
		}
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("prefs are %s on the server, want %v", raw, want)
		}
		return nil
	}
}
