# An existing Appwrite account, by ID.
resource "appwrite_organization_membership" "jane" {
  user_id = var.jane_user_id
  roles   = ["developer"]
}

# By email address. Appwrite adds the account with this address, or creates
# one named `name` if there is none.
resource "appwrite_organization_membership" "finance" {
  email = "finance@example.com"
  name  = "Finance"
  roles = ["billing"]
}

variable "jane_user_id" {
  type = string
}
