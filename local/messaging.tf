resource "appwrite_messaging_topic" "announcements" {
  name = "announcements"
}

resource "appwrite_messaging_provider" "sendgrid" {
  name       = "sendgrid"
  type       = "sendgrid"
  api_key    = "SG.test"
  from_email = "noreply@example.com"
  from_name  = "application"
}

resource "appwrite_messaging_subscriber" "john_announcements" {
  topic_id  = appwrite_messaging_topic.announcements.id
  target_id = appwrite_auth_user_target.john_alerts.id
}
