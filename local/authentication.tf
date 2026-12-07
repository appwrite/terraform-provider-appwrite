resource "appwrite_auth_user" "john" {
  name     = "John Doe"
  email    = "john2@example.com"
  password = "securepassword123"
  labels   = ["admin"]
}

resource "appwrite_auth_team" "engineering" {
  name = "Engineering"
}

resource "appwrite_auth_team" "marketing" {
  name  = "Marketing"
  roles = ["owner", "editor"]
}

# An existing user, added by ID. A server-side membership is confirmed at once.
resource "appwrite_auth_team_membership" "john_engineering" {
  team_id = appwrite_auth_team.engineering.id
  user_id = appwrite_auth_user.john.id
  roles   = ["developer"]
}

# A second address for John, delivered through the SendGrid provider.
resource "appwrite_auth_user_target" "john_alerts" {
  user_id       = appwrite_auth_user.john.id
  provider_type = "email"
  identifier    = "john.alerts@example.com"
  name          = "Alerts inbox"
  provider_id   = appwrite_messaging_provider.sendgrid.id
}

resource "appwrite_auth_user_target" "john_phone" {
  user_id       = appwrite_auth_user.john.id
  provider_type = "sms"
  identifier    = "+14155550100"
}
