package project_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"

	"github.com/appwrite/terraform-provider-appwrite/internal/acceptance"
)

const projectLDAP = "appwrite_project_ldap.test"

// TestAccProjectLDAP_disabled saves an LDAP configuration with LDAP sign-in
// off. Appwrite only connects to the directory, and only asks for the LDAP
// add-on, when LDAP is enabled, so this needs neither. It still resolves the
// hosts to refuse private addresses, so they must be public names.
func TestAccProjectLDAP_disabled(t *testing.T) {
	full := `
resource "appwrite_project_ldap" "test" {
  enabled                  = false
  hosts                    = ["example.com", "example.net"]
  port                     = 1636
  verification             = false
  timeout                  = 5
  base_dn                  = "ou=people,dc=tf-acc-test,dc=example,dc=com"
  bind_dn                  = "cn=tf-acc-test,dc=example,dc=com"
  bind_password_wo         = "tf-acc-password"
  bind_password_wo_version = 1
  user_filter              = "(|(uid={username})(mail={username}))"
  required_group_dn        = "cn=staff,dc=example,dc=com"
  id_attribute             = "objectGUID"
  phone_attribute          = "mobile"
}
`
	// The optional settings left out go back to their defaults, and the port
	// follows the new encryption. Changing the hosts needs the password
	// again, which the provider always sends.
	trimmed := `
resource "appwrite_project_ldap" "test" {
  enabled                  = false
  hosts                    = ["example.org"]
  encryption               = "starttls"
  base_dn                  = "ou=people,dc=tf-acc-test,dc=example,dc=com"
  bind_dn                  = "cn=tf-acc-test,dc=example,dc=com"
  bind_password_wo         = "tf-acc-password"
  bind_password_wo_version = 1
}
`
	acceptance.ResourceTest(t, resource.TestCase{
		PreCheck:                 func() { acceptance.CloudPreCheck(t) },
		ProtoV6ProviderFactories: acceptance.ProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_11_0),
		},
		Steps: []resource.TestStep{
			{
				Config: full,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectLDAP, "id", os.Getenv("APPWRITE_PROJECT_ID")),
					resource.TestCheckResourceAttr(projectLDAP, "port", "1636"),
					resource.TestCheckResourceAttr(projectLDAP, "encryption", "ldaps"),
					resource.TestCheckNoResourceAttr(projectLDAP, "bind_password_wo"),
					checkLDAPOnServer(t, func(p *models.Project) error {
						if p.LdapEnabled || len(p.LdapHosts) != 2 || p.LdapHosts[0] != "example.com" ||
							p.LdapPort != 1636 || p.LdapVerification || p.LdapTimeout != 5 ||
							p.LdapUserFilter != "(|(uid={username})(mail={username}))" ||
							p.LdapIdAttribute != "objectGUID" || p.LdapPhoneAttribute != "mobile" {
							return fmt.Errorf("unexpected LDAP configuration on the server: %+v", ldapFields(p))
						}
						return nil
					}),
				),
			},
			{
				ResourceName:            projectLDAP,
				ImportState:             true,
				ImportStateId:           os.Getenv("APPWRITE_PROJECT_ID"),
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"bind_password_wo_version"},
			},
			{
				Config: trimmed,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(projectLDAP, "port", "389"),
					resource.TestCheckResourceAttr(projectLDAP, "user_filter", "(uid={username})"),
					resource.TestCheckNoResourceAttr(projectLDAP, "required_group_dn"),
					checkLDAPOnServer(t, func(p *models.Project) error {
						if len(p.LdapHosts) != 1 || p.LdapHosts[0] != "example.org" || p.LdapPort != 389 ||
							p.LdapEncryption != "starttls" || !p.LdapVerification || p.LdapTimeout != 10 ||
							p.LdapRequiredGroupDn != "" || p.LdapIdAttribute != "entryUUID" || p.LdapPhoneAttribute != "" {
							return fmt.Errorf("unexpected LDAP configuration on the server: %+v", ldapFields(p))
						}
						return nil
					}),
				),
			},
			acceptance.ExpectEmptyPlanAfterApply(trimmed),
		},
	})
}

func checkLDAPOnServer(t *testing.T, check func(*models.Project) error) resource.TestCheckFunc {
	return func(*terraform.State) error {
		p, err := appwrite.NewProject(acceptance.ProjectClient(t)).Get()
		if err != nil {
			return err
		}
		return check(p)
	}
}

func ldapFields(p *models.Project) map[string]any {
	return map[string]any{
		"enabled": p.LdapEnabled, "hosts": p.LdapHosts, "port": p.LdapPort, "encryption": p.LdapEncryption,
		"verification": p.LdapVerification, "timeout": p.LdapTimeout, "baseDn": p.LdapBaseDn,
		"bindDn": p.LdapBindDn, "userFilter": p.LdapUserFilter, "requiredGroupDn": p.LdapRequiredGroupDn,
		"idAttribute": p.LdapIdAttribute, "emailAttribute": p.LdapEmailAttribute,
		"nameAttribute": p.LdapNameAttribute, "phoneAttribute": p.LdapPhoneAttribute,
	}
}
