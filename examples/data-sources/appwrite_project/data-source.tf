data "appwrite_project" "production" {
  id = "production"
}

output "production_region" {
  value = data.appwrite_project.production.region
}
