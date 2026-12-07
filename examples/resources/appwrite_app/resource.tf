resource "appwrite_auth_team" "integrations" {
  name = "Integrations"
}

# A server-side web app that signs users in with a client secret.
resource "appwrite_app" "dashboard" {
  id            = "dashboard"
  name          = "Dashboard"
  redirect_uris = ["https://dashboard.example.com/oauth/callback"]

  description        = "Reads your projects to build reports."
  client_uri         = "https://dashboard.example.com"
  privacy_policy_url = "https://dashboard.example.com/privacy"
  contacts           = ["security@example.com"]
  labels             = ["internal"]
  team_id            = appwrite_auth_team.integrations.id
}

# A mobile app that cannot keep a secret and signs in with PKCE.
resource "appwrite_app" "mobile" {
  name          = "Mobile"
  type          = "public"
  redirect_uris = ["com.example.mobile:/oauth"]
}
