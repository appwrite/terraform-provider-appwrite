data "appwrite_site_domain" "landing" {
  site_id = "64f2cd7e27bda9f23ab6"
}

output "site_domain" {
  value = data.appwrite_site_domain.landing.domain
}
