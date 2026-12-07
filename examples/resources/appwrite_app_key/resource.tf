resource "appwrite_app" "dashboard" {
  name          = "Dashboard"
  redirect_uris = ["https://dashboard.example.com/oauth/callback"]
}

resource "appwrite_app_key" "dashboard" {
  app_id = appwrite_app.dashboard.id
}

# The app's backend sends the key with its app ID to list installations.
resource "appwrite_function_variable" "app_key" {
  function_id = "dashboard-backend"
  key         = "APPWRITE_APP_KEY"
  value       = appwrite_app_key.dashboard.secret
  secret      = true
}
