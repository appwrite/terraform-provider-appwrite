resource "appwrite_analytics_property" "website" {
  name   = "Website"
  domain = "example.com"
}

resource "appwrite_analytics_annotation" "pricing_launch" {
  id          = "pricing-launch"
  property_id = appwrite_analytics_property.website.id
  date        = "2026-11-01T10:00:00Z"
  content     = "Launched the new pricing page"
}
