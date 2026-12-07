package file_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

const tokenAddress = "appwrite_storage_file_token.test"

func TestAccStorageFileTokenResource_basic(t *testing.T) {
	// Appwrite refuses an expiry in the past, so the dates are relative to the
	// run, and written with an offset to check that a different spelling of
	// the instant Appwrite returns does not show as a change.
	expire := time.Now().Add(30 * 24 * time.Hour).In(time.FixedZone("", 2*60*60)).Truncate(time.Second).Format(time.RFC3339)
	later := time.Now().Add(60 * 24 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339)

	config := func(expireLine string) string {
		return fmt.Sprintf(`
resource "appwrite_storage_bucket" "test" {
  name = "tf-acc-test-file-token"
}

resource "appwrite_storage_file" "test" {
  bucket_id = appwrite_storage_bucket.test.id
  name      = "test.txt"
  file_path = "testdata/test.txt"
}

resource "appwrite_storage_file_token" "test" {
  bucket_id = appwrite_storage_bucket.test.id
  file_id   = appwrite_storage_file.test.id
  %s
}
`, expireLine)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(tokenAddress, "id"),
					resource.TestCheckResourceAttrPair(tokenAddress, "bucket_id", "appwrite_storage_bucket.test", "id"),
					resource.TestCheckResourceAttrPair(tokenAddress, "file_id", "appwrite_storage_file.test", "id"),
					resource.TestCheckNoResourceAttr(tokenAddress, "expire"),
					resource.TestCheckResourceAttrSet(tokenAddress, "secret"),
					resource.TestCheckResourceAttr(tokenAddress, "accessed_at", ""),
					resource.TestCheckResourceAttrSet(tokenAddress, "created_at"),
				),
			},
			{
				// The token names its own bucket and file, so the token ID
				// alone imports it.
				ResourceName:      tokenAddress,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config(fmt.Sprintf("expire = %q", expire)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(tokenAddress, plancheck.ResourceActionUpdate),
						plancheck.ExpectUnknownValue(tokenAddress, tfjsonpath.New("secret")),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(tokenAddress, "expire", expire),
					resource.TestCheckResourceAttrSet(tokenAddress, "secret"),
				),
			},
			acceptance.ExpectEmptyPlanAfterApply(config(fmt.Sprintf("expire = %q", expire))),
			{
				Config: config(fmt.Sprintf("expire = %q", later)),
				Check:  resource.TestCheckResourceAttr(tokenAddress, "expire", later),
			},
			{
				// Removing expire makes the token permanent again.
				Config: config(""),
				Check:  resource.TestCheckNoResourceAttr(tokenAddress, "expire"),
			},
			{
				ResourceName: tokenAddress,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[tokenAddress]
					if !ok {
						return "", fmt.Errorf("resource %s not found in state", tokenAddress)
					}
					return rs.Primary.Attributes["project_id"] + "/" + rs.Primary.ID, nil
				},
				ImportStateVerify: true,
			},
		},
	})
}
