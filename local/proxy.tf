# Serve the landing page site on a custom domain. Opt-in: set proxy_domain to a
# domain you control. Until its DNS points at Appwrite the rule stays unverified.
resource "appwrite_proxy_rule" "landing_page" {
  count = var.proxy_domain == null ? 0 : 1

  domain      = var.proxy_domain
  type        = "site"
  resource_id = appwrite_site.landing_page.id
}
