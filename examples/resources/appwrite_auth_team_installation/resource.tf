resource "appwrite_auth_team" "acme" {
  name = "Acme"
}

resource "appwrite_app" "reports" {
  name          = "Reports"
  redirect_uris = ["https://reports.example.com/oauth/callback"]
  # Scopes the project's OAuth2 server allows installations to ask for.
  installation_scopes = ["reports.read"]
}

resource "appwrite_auth_team_installation" "reports" {
  team_id = appwrite_auth_team.acme.id
  app_id  = appwrite_app.reports.id

  # Entries the app reads to decide what the installation covers.
  authorization_details = jsonencode([
    { type = "workspace", ids = ["sales"] },
  ])

  # The installation holds the scopes the app asked for when it was created or
  # last updated. Reinstall when the app asks for different ones.
  lifecycle {
    replace_triggered_by = [appwrite_app.reports.installation_scopes]
  }
}
