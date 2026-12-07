# Opt-in: set domain to one you control.

resource "appwrite_domain" "sandbox" {
  count = var.domain == null ? 0 : 1

  domain = var.domain
}

resource "appwrite_domain_record" "www" {
  count = var.domain == null ? 0 : 1

  domain_id = appwrite_domain.sandbox[0].id
  type      = "CNAME"
  name      = "www"
  value     = "sandbox.appwrite.network"
  ttl       = 300
}

resource "appwrite_domain_record" "spf" {
  count = var.domain == null ? 0 : 1

  domain_id = appwrite_domain.sandbox[0].id
  type      = "TXT"
  name      = "@"
  value     = "v=spf1 -all"
  comment   = "Terraform sandbox: this domain sends no mail"
}

# Read the domain back by name, the way a config that does not own it would.
data "appwrite_domain" "sandbox" {
  count = var.domain == null ? 0 : 1

  domain = appwrite_domain.sandbox[0].domain
}

# appwrite_domain_nameservers_verification is left out on purpose: it blocks
# until the registrar delegates the domain, up to its create timeout.
# appwrite_domain_nameservers only works on a domain registered through Appwrite.
