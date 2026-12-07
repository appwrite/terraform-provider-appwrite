package organization_test

import (
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

const membershipAddress = "appwrite_organization_membership.test"

// Organization memberships need an organization API key, which self-hosted
// Appwrite does not issue, and an Appwrite account to add. A membership given
// by email creates an account for an address that has none, which nothing
// with an organization key can delete again, so this test adds an existing
// account by ID instead. It stays off unless APPWRITE_CLOUD_TESTS,
// APPWRITE_ORGANIZATION_ID and APPWRITE_TEST_ORGANIZATION_MEMBER_ID, the ID of
// an account that is not a member of the organization, are set.
func TestAccOrganizationMembershipResource_basic(t *testing.T) {
	userID := os.Getenv("APPWRITE_TEST_ORGANIZATION_MEMBER_ID")
	config := func(roles string) string {
		return fmt.Sprintf(`
resource "appwrite_organization_membership" "test" {
  user_id = %q
  roles   = %s
}
`, userID, roles)
	}

	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck: func() {
			acceptance.CloudPreCheck(t)
			acceptance.OrganizationPreCheck(t)
			if userID == "" {
				t.Skip("APPWRITE_TEST_ORGANIZATION_MEMBER_ID must name an Appwrite account that is not a member of the organization")
			}
		},
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "appwrite_organization_membership" "test" {
  user_id = %q
  email   = "tf-acc-test@example.com"
  roles   = ["developer"]
}
`, userID),
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
			},
			{
				Config: config(`["developer"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(membershipAddress, "id"),
					resource.TestCheckResourceAttr(membershipAddress, "user_id", userID),
					resource.TestCheckResourceAttr(membershipAddress, "roles.#", "1"),
					resource.TestCheckTypeSetElemAttr(membershipAddress, "roles.*", "developer"),
					// Created with an organization key, a membership is
					// confirmed at once and no invitation is sent.
					resource.TestCheckResourceAttr(membershipAddress, "confirm", "true"),
					resource.TestCheckResourceAttrSet(membershipAddress, "joined_at"),
					resource.TestCheckResourceAttrSet(membershipAddress, "user_email"),
					resource.TestCheckNoResourceAttr(membershipAddress, "email"),
					resource.TestCheckResourceAttrSet(membershipAddress, "created_at"),
				),
			},
			{
				// The organization comes from the provider, so the membership
				// ID alone imports it.
				ResourceName:      membershipAddress,
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				Config: config(`["billing", "developer"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(membershipAddress, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(membershipAddress, "roles.#", "2"),
					resource.TestCheckTypeSetElemAttr(membershipAddress, "roles.*", "billing"),
					resource.TestCheckTypeSetElemAttr(membershipAddress, "roles.*", "developer"),
				),
			},
			// Order does not matter.
			acceptance.ExpectEmptyPlanAfterApply(config(`["developer", "billing"]`)),
		},
	})
}
