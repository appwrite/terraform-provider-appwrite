data "appwrite_waf_rule" "login_limit" {
  id = "login-rate-limit"
}

output "login_limit_per_minute" {
  value = data.appwrite_waf_rule.login_limit.limit
}
