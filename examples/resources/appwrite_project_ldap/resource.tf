variable "ldap_bind_password" {
  type      = string
  sensitive = true
  ephemeral = true
}

resource "appwrite_project_ldap" "example" {
  hosts   = ["ldap1.example.com", "ldap2.example.com"]
  base_dn = "ou=people,dc=example,dc=com"

  bind_dn                  = "cn=appwrite,ou=services,dc=example,dc=com"
  bind_password_wo         = var.ldap_bind_password
  bind_password_wo_version = 1

  # Active Directory
  user_filter       = "(sAMAccountName={username})"
  id_attribute      = "objectGUID"
  required_group_dn = "cn=staff,ou=groups,dc=example,dc=com"
}
