# An environment that starts with the project's database structure and
# storage buckets, but none of its rows, files or users.
resource "appwrite_project_environment" "staging" {
  id   = "staging"
  name = "Staging"

  resources = [
    "database",
    "table",
    "column",
    "index",
    "bucket",
    "function",
    "environment-variable",
  ]
}
