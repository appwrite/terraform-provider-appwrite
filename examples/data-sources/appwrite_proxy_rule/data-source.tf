data "appwrite_proxy_rule" "api" {
  domain = "api.example.com"
}

output "api_domain_status" {
  value = data.appwrite_proxy_rule.api.status
}
