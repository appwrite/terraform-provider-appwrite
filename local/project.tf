# Settings of the project the provider points at. These are singletons or
# project-wide, so destroying them returns the project to Appwrite's defaults.

resource "appwrite_project_platform" "web" {
  type     = "web"
  name     = "Sandbox web app"
  hostname = "localhost"
}

resource "appwrite_project_platform" "previews" {
  type     = "web"
  name     = "Sandbox previews"
  hostname = "*.preview.example.com"
}

resource "appwrite_project_variable" "api_url" {
  key    = "SANDBOX_API_URL"
  value  = "https://api.example.com"
  secret = false
}

resource "appwrite_project_mock_phone" "app_review" {
  number = "+15555550100"
  otp    = "123456"
}

# Anything not set here is kept at, or returned to, Appwrite's default.
resource "appwrite_project_auth_policies" "sandbox" {
  password_history = 5
  session_limit    = 10

  password_strength = {
    min = 10
  }
}

# --- Custom SMTP and an email template: opt-in, needs a real mail server -----

resource "appwrite_project_smtp" "custom" {
  count = var.smtp == null ? 0 : 1

  host                = var.smtp.host
  port                = var.smtp.port
  secure              = "tls"
  username            = var.smtp.username
  password_wo         = var.smtp.password
  password_wo_version = var.smtp.password_version
  sender_email        = var.smtp.sender_email
  sender_name         = var.smtp.sender_name
}

resource "appwrite_project_email_template" "verification" {
  count = var.smtp == null ? 0 : 1

  type    = "verification"
  locale  = "en"
  subject = "Verify your {{project}} account"
  message = <<-HTML
    <p>Hello {{user}},</p>
    <p>Follow <a href="{{redirect}}">this link</a> to verify your email address.</p>
  HTML

  depends_on = [appwrite_project_smtp.custom]
}
