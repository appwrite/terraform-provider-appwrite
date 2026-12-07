resource "appwrite_auth_user" "john" {
  name     = "john doe"
  email    = "john@example.com"
  password = var.user_password
}

resource "appwrite_auth_user" "admin" {
  name     = "admin"
  email    = "admin@example.com"
  password = var.admin_password
  labels   = ["admin", "staff"]
}

# Migrate a user from another system without resetting their password.
# Appwrite checks the password against the hash at sign-in.
resource "appwrite_auth_user" "migrated" {
  name  = "migrated user"
  email = "migrated@example.com"
  password_hash = {
    algorithm = "bcrypt"
    hash      = var.migrated_password_hash
  }
}
