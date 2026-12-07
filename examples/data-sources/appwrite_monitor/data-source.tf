data "appwrite_monitor" "api" {
  id = "api-health"
}

output "api_monitor_status" {
  value = data.appwrite_monitor.api.status
}
