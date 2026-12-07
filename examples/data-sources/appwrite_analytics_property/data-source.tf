data "appwrite_analytics_property" "website" {
  id = "website"
}

output "website_analytics_origins" {
  value = data.appwrite_analytics_property.website.allowed_origins
}
