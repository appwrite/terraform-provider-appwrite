resource "appwrite_project_prefs" "example" {
  prefs = jsonencode({
    theme   = "dark"
    support = "support@example.com"
  })
}
