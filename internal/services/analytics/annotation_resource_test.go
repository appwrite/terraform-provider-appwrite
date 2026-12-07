package analytics_test

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const annotationAddress = "appwrite_analytics_annotation.test"

func annotationConfig(date, content string) string {
	return fmt.Sprintf(`
resource "appwrite_analytics_property" "test" {
  name = "tf-acc-test-annotated"
}

resource "appwrite_analytics_annotation" "test" {
  property_id = appwrite_analytics_property.test.id
  date        = %q
  content     = %q
}
`, date, content)
}

// Analytics is served only by Appwrite Cloud. This test stays off unless
// APPWRITE_CLOUD_TESTS is set.
func TestAccAnalyticsAnnotationResource_basic(t *testing.T) {
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      annotationConfig("2026-11-01T10:00:00Z", "   "),
				ExpectError: regexp.MustCompile(`must not be blank`),
			},
			{
				Config:      annotationConfig("yesterday", "Launch"),
				ExpectError: regexp.MustCompile(`RFC 3339`),
			},
			{
				// Appwrite returns the date as 2026-11-01T10:00:00.000+00:00;
				// the configured spelling stays in state.
				Config: annotationConfig("2026-11-01T12:00:00+02:00", "Launched the pricing page"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet(annotationAddress, "id"),
					resource.TestCheckResourceAttrPair(annotationAddress, "property_id", "appwrite_analytics_property.test", "id"),
					resource.TestCheckResourceAttr(annotationAddress, "date", "2026-11-01T12:00:00+02:00"),
					resource.TestCheckResourceAttr(annotationAddress, "content", "Launched the pricing page"),
					// Created with an API key, an annotation has no author.
					resource.TestCheckResourceAttr(annotationAddress, "user_id", ""),
					resource.TestCheckResourceAttrSet(annotationAddress, "created_at"),
				),
			},
			acceptance.ExpectEmptyPlanAfterApply(annotationConfig("2026-11-01T12:00:00+02:00", "Launched the pricing page")),
			{
				ResourceName: annotationAddress,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[annotationAddress]
					if !ok {
						return "", fmt.Errorf("resource %s not found in state", annotationAddress)
					}
					return rs.Primary.Attributes["property_id"] + "/" + rs.Primary.ID, nil
				},
				ImportStateVerify: true,
				// Import has only the server's spelling of the date.
				ImportStateVerifyIgnore: []string{"date"},
			},
			{
				Config: annotationConfig("2026-11-04T08:30:00Z", "  Moved  "),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(annotationAddress, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(annotationAddress, "date", "2026-11-04T08:30:00Z"),
					resource.TestCheckResourceAttr(annotationAddress, "content", "  Moved  "),
				),
			},
		},
	})
}
