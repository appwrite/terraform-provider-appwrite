package user_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestAccUserResource_basic(t *testing.T) {
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccUserConfig("test-user", "Test User", "test@example.com"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "id", "test-user"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "name", "Test User"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "email", "test@example.com"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "status", "true"),
					resource.TestCheckResourceAttrSet("appwrite_auth_user.test", "created_at"),
				),
			},
			{
				ResourceName:            "appwrite_auth_user.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
			{
				Config: testAccUserConfig("test-user", "Updated User", "updated@example.com"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "name", "Updated User"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "email", "updated@example.com"),
				),
			},
		},
	})
}

func TestAccUserResource_with_labels(t *testing.T) {
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "appwrite_auth_user" "test" {
  id       = "admin-user"
  name     = "Admin"
  email    = "admin@example.com"
  password = "securepassword123"
  labels   = ["admin", "staff"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "labels.#", "2"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "labels.0", "admin"),
					resource.TestCheckResourceAttr("appwrite_auth_user.test", "labels.1", "staff"),
				),
			},
		},
	})
}

func testAccUserConfig(id, name, email string) string {
	return fmt.Sprintf(`
resource "appwrite_auth_user" "test" {
  id       = %q
  name     = %q
  email    = %q
  password = "testpassword123"
}
`, id, name, email)
}

// Appwrite stores a user's password hash as given and checks it only at
// sign-in, so any well-formed hash creates the user.
const (
	testBcryptHash = "$2y$10$Fd7vlEnBXJ.LBY5Yd2l3xOVYvmZbBBcI4Xp2P0F/kcCXGGwoUD0/S"
	testMD5Hash    = "5f4dcc3b5aa765d61d8327deb882cf99"
)

func TestAccUserResource_passwordHash(t *testing.T) {
	acceptance.ResourceTestAllowingReplace(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccUserPasswordHashConfig(`algorithm = "bcrypt"
    hash      = "` + testBcryptHash + `"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.hash", "id", "tf-acc-test-hash-user"),
					resource.TestCheckResourceAttr("appwrite_auth_user.hash", "name", "Hash User"),
					resource.TestCheckResourceAttr("appwrite_auth_user.hash", "phone", "+14155550142"),
					resource.TestCheckResourceAttr("appwrite_auth_user.hash", "password_hash.algorithm", "bcrypt"),
					resource.TestCheckNoResourceAttr("appwrite_auth_user.hash", "password"),
				),
			},
			{
				// Appwrite never returns the hash, so an import has none.
				ResourceName:            "appwrite_auth_user.hash",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password_hash"},
			},
			{
				// The hash is used only to create the user, so a new one
				// replaces it.
				Config: testAccUserPasswordHashConfig(`algorithm = "md5"
    hash      = "` + testMD5Hash + `"`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("appwrite_auth_user.hash", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("appwrite_auth_user.hash", "password_hash.algorithm", "md5"),
			},
			{
				Config: testAccUserPasswordHashConfig(`algorithm = "scrypt"
    hash      = "` + testMD5Hash + testMD5Hash + `"
    salt      = "tf-acc-test-salt"
    cpu_cost  = 16384`),
				Check: resource.TestCheckResourceAttr("appwrite_auth_user.hash", "password_hash.cpu_cost", "16384"),
			},
		},
	})
}

func testAccUserPasswordHashConfig(hash string) string {
	return fmt.Sprintf(`
resource "appwrite_auth_user" "hash" {
  id    = "tf-acc-test-hash-user"
  name  = "Hash User"
  email = "tf-acc-test-hash-user@example.com"
  phone = "+14155550142"
  password_hash = {
    %s
  }
}
`, hash)
}

func TestAccUserResource_prefsAndMFA(t *testing.T) {
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.PreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccUserPrefsConfig(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "prefs", "{}"),
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "mfa", "false"),
				),
			},
			{
				// jsonencode sorts keys and Appwrite keeps them in the order
				// sent; neither is a diff.
				Config: testAccUserPrefsConfig(`prefs = jsonencode({ theme = "dark", digest = { weekly = true }, limit = 10 })
  mfa   = true`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "prefs",
						`{"digest":{"weekly":true},"limit":10,"theme":"dark"}`),
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "mfa", "true"),
				),
			},
			{
				ResourceName:            "appwrite_auth_user.prefs",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
			{
				Config: testAccUserPrefsConfig(`prefs = "{\"theme\": \"light\"}"
  mfa   = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "prefs", `{"theme": "light"}`),
					resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "mfa", "false"),
				),
			},
			{
				// Removing them from the configuration leaves them as they are.
				Config: testAccUserPrefsConfig(""),
				Check:  resource.TestCheckResourceAttr("appwrite_auth_user.prefs", "prefs", `{"theme": "light"}`),
			},
			{
				Config:      testAccUserPrefsConfig(`prefs = "{}"`),
				ExpectError: regexp.MustCompile(`User preferences cannot be cleared`),
			},
		},
	})
}

func testAccUserPrefsConfig(extra string) string {
	return fmt.Sprintf(`
resource "appwrite_auth_user" "prefs" {
  id       = "tf-acc-test-prefs-user"
  email    = "tf-acc-test-prefs-user@example.com"
  password = "tf-acc-test-password"
  %s
}
`, extra)
}
