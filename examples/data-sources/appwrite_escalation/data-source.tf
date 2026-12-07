data "appwrite_escalation" "on_call" {
  id = "on-call"
}

resource "appwrite_monitor" "api" {
  type          = "http"
  name          = "API health"
  url           = "https://api.example.com/health"
  escalation_id = data.appwrite_escalation.on_call.id
}
