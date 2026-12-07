# A scratch project. Opt-in, since plans cap how many projects an organization
# has and a free one may already be at its limit.
resource "appwrite_project" "scratch" {
  count = var.create_project ? 1 : 0

  id     = "${var.prefix}-project"
  name   = "Terraform sandbox"
  region = var.project_region
}

# appwrite_project_key is not exercised here: Appwrite has no route to create a
# project key, only to manage one made in the Console. To try it, create a key
# in the Console and import it:
#
#   terraform import appwrite_project_key.sandbox <organization-id>/<project-id>/<key-id>
