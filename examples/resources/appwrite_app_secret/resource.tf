resource "appwrite_app" "dashboard" {
  name          = "Dashboard"
  redirect_uris = ["https://dashboard.example.com/oauth/callback"]
}

resource "appwrite_app_secret" "dashboard" {
  app_id = appwrite_app.dashboard.id
}

# Hand the secret to the app's deployment, for example as a function variable.
resource "appwrite_function_variable" "client_secret" {
  function_id = "dashboard-backend"
  key         = "OAUTH_CLIENT_SECRET"
  value       = appwrite_app_secret.dashboard.secret
  secret      = true
}
