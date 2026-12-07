# Resources only Appwrite Cloud serves. Turn them off with cloud = false.

# --- Analytics ---------------------------------------------------------------

resource "appwrite_analytics_property" "website" {
  count = var.cloud ? 1 : 0

  name            = "Sandbox website"
  domain          = "example.com"
  allowed_origins = ["https://example.com"]
}

resource "appwrite_analytics_property" "app" {
  count = var.cloud ? 1 : 0

  name = "Sandbox mobile app"
  type = "mobile"
}

# --- Monitors ----------------------------------------------------------------
# The rules are chosen so a healthy target never matches them: a sandbox that
# pages someone is a sandbox nobody runs twice.

resource "appwrite_monitor" "http" {
  count = var.cloud ? 1 : 0

  type = "http"
  name = "Sandbox health"
  url  = var.monitor_url

  headers = {
    X-Sandbox = "terraform"
  }

  rules = [
    jsonencode({ method = "notBetween", attribute = "statusCode", values = [200, 299] }),
  ]

  interval      = 300
  severity      = "info"
  escalation_id = var.escalation_id
}

resource "appwrite_monitor" "tcp" {
  count = var.cloud ? 1 : 0

  type     = "tcp"
  name     = "Sandbox HTTPS port"
  host     = "cloud.appwrite.io"
  port     = 443
  interval = 300
}

resource "appwrite_monitor" "bandwidth" {
  count = var.cloud ? 1 : 0

  type = "usage"
  name = "Sandbox bandwidth over 50 GB a day"

  rules = [
    jsonencode({ method = "greaterThan", attribute = "network.outbound", values = [50000000000] }),
  ]

  window = 86400
  notify = ["owner"]
}

# --- WAF ---------------------------------------------------------------------
# Conditions match a user agent nothing real sends, so the rules are exercised
# without changing what the sandbox project lets through.

resource "appwrite_waf_rule" "bypass" {
  count = var.cloud ? 1 : 0

  type     = "bypass"
  name     = "Sandbox bypass"
  priority = -100
  conditions = [
    jsonencode({ method = "equal", attribute = "ip", values = ["198.51.100.0/24"] }),
  ]
}

resource "appwrite_waf_rule" "deny" {
  count = var.cloud ? 1 : 0

  type        = "deny"
  name        = "Sandbox deny"
  description = "Blocks a user agent nothing real sends"
  conditions = [
    jsonencode({ method = "contains", attribute = "userAgent", values = ["tf-sandbox-blocked"] }),
  ]
}

resource "appwrite_waf_rule" "rate_limit" {
  count = var.cloud ? 1 : 0

  type     = "rateLimit"
  name     = "Sandbox rate limit"
  limit    = 10
  interval = 60
  strategy = "slidingWindow"
  conditions = [
    jsonencode({ method = "equal", attribute = "method", values = ["POST"] }),
    jsonencode({ method = "contains", attribute = "userAgent", values = ["tf-sandbox-limited"] }),
  ]
}
