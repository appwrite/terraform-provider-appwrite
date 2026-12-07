output "database_name" {
  value = data.appwrite_tablesdb.main.name
}

output "bucket_name" {
  value = data.appwrite_storage_bucket.uploads.name
}

output "user_name" {
  value = data.appwrite_auth_user.john.name
}

output "team_name" {
  value = data.appwrite_auth_team.engineering.name
}

output "function_runtime" {
  value = data.appwrite_function.process_order.runtime
}

output "site_framework" {
  value = data.appwrite_site.landing_page.framework
}

output "topic_name" {
  value = data.appwrite_messaging_topic.announcements.name
}

output "webhook_url" {
  value = data.appwrite_webhook.order_events.url
}

output "team_membership_confirmed" {
  value = appwrite_auth_team_membership.john_engineering.confirm
}

output "monitor_statuses" {
  description = "Whether each monitor is firing, as of its last evaluation."
  value = {
    for m in concat(appwrite_monitor.http, appwrite_monitor.tcp, appwrite_monitor.bandwidth) : m.name => m.status
  }
}

output "proxy_rule_status" {
  value = one(appwrite_proxy_rule.landing_page[*].status)
}
