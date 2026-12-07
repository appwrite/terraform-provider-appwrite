package acceptance

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	sdkclient "github.com/appwrite/sdk-for-go/v7/client"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

// fetchFunc asks the server for the resource an instance's state describes. It
// returns the SDK error unchanged, because the whole point is to tell a 404
// apart from a transport failure: the first means the delete worked, the second
// means the check could not be performed and must not be reported as a pass.
type fetchFunc func(t *testing.T, attrs map[string]string) error

// errReset is what a fetchFunc returns for a resource that configures
// something every project always has, such as an OAuth2 provider. Such a
// thing cannot be absent, so destroying the resource resets it instead, and
// the check proves the reset rather than a 404.
var errReset = errors.New("reset to its unconfigured state")

// destroyChecks maps a resource type to the call that proves it is gone.
//
// Deliberately central rather than per-service: a registry each service package
// could append to is a registry a new service can forget to append to, and the
// gap would be invisible. Here the coverage test below can see the whole set at
// once and compare it against what the provider actually registers.
var destroyChecks = map[string]fetchFunc{
	"appwrite_webhook": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewWebhooks(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_auth_user": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewUsers(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_auth_team": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTeams(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	// A membership of a deleted team reads as team_not_found, a 404 like
	// membership_not_found, so this holds whichever went first.
	"appwrite_auth_team_membership": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTeams(projectScoped(t, attrs)).GetMembership(attrs["team_id"], attrs["id"])
		return err
	},
	"appwrite_messaging_topic": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewMessaging(projectScoped(t, attrs)).GetTopic(attrs["id"])
		return err
	},
	"appwrite_messaging_provider": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewMessaging(projectScoped(t, attrs)).GetProvider(attrs["id"])
		return err
	},
	"appwrite_messaging_subscriber": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewMessaging(projectScoped(t, attrs)).GetSubscriber(attrs["topic_id"], attrs["id"])
		return err
	},
	"appwrite_auth_user_target": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewUsers(projectScoped(t, attrs)).GetTarget(attrs["user_id"], attrs["id"])
		return err
	},
	"appwrite_storage_bucket": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewStorage(projectScoped(t, attrs)).GetBucket(attrs["id"])
		return err
	},
	"appwrite_storage_file": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewStorage(projectScoped(t, attrs)).GetFile(attrs["bucket_id"], attrs["id"])
		return err
	},
	// A token outlives its file and bucket, so this holds whichever the
	// destroy reached first.
	"appwrite_storage_file_token": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTokens(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_function": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewFunctions(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_function_variable": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewFunctions(projectScoped(t, attrs)).GetVariable(attrs["function_id"], attrs["id"])
		return err
	},
	"appwrite_function_deployment": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewFunctions(projectScoped(t, attrs)).GetDeployment(attrs["function_id"], attrs["id"])
		return err
	},
	"appwrite_site": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewSites(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_site_variable": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewSites(projectScoped(t, attrs)).GetVariable(attrs["site_id"], attrs["id"])
		return err
	},
	"appwrite_site_deployment": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewSites(projectScoped(t, attrs)).GetDeployment(attrs["site_id"], attrs["id"])
		return err
	},
	"appwrite_tablesdb": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTablesDB(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_tablesdb_table": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTablesDB(projectScoped(t, attrs)).GetTable(attrs["database_id"], attrs["id"])
		return err
	},
	"appwrite_tablesdb_index": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTablesDB(projectScoped(t, attrs)).GetIndex(attrs["database_id"], attrs["table_id"], attrs["key"])
		return err
	},
	"appwrite_tablesdb_row": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTablesDB(projectScoped(t, attrs)).GetRow(attrs["database_id"], attrs["table_id"], attrs["id"])
		return err
	},
	// Columns are read through the raw API rather than the SDK, because the
	// SDK's type matching does not cover every column type. The destroy check
	// has to use the same path or it would report a 404 for types the SDK
	// simply cannot decode.
	"appwrite_tablesdb_column": func(t *testing.T, attrs map[string]string) error {
		_, err := common.GetColumnRaw(projectScoped(t, attrs), attrs["database_id"], attrs["table_id"], attrs["key"])
		return err
	},
	"appwrite_project_variable": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewProject(projectScoped(t, attrs)).GetVariable(attrs["id"])
		return err
	},
	"appwrite_proxy_rule": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewProxy(projectScoped(t, attrs)).GetRule(attrs["id"])
		return err
	},
	"appwrite_project_environment": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewProject(projectScoped(t, attrs)).GetEnvironment(attrs["id"])
		return err
	},
	"appwrite_project_platform": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewProject(projectScoped(t, attrs)).GetPlatform(attrs["id"])
		return err
	},
	"appwrite_waf_rule": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewWaf(projectScoped(t, attrs)).GetRule(attrs["id"])
		return err
	},
	"appwrite_analytics_property": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewAnalytics(projectScoped(t, attrs)).GetProperty(attrs["id"])
		return err
	},
	// An annotation of a deleted property reads as not found, so this holds
	// whichever went first.
	"appwrite_analytics_annotation": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewAnalytics(projectScoped(t, attrs)).GetAnnotation(attrs["property_id"], attrs["id"])
		return err
	},
	"appwrite_app": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewApps(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	// A secret of a deleted app reads as app_not_found, a 404 like
	// app_secret_not_found, so this holds whichever went first.
	"appwrite_app_secret": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewApps(projectScoped(t, attrs)).GetSecret(attrs["app_id"], attrs["id"])
		return err
	},
	"appwrite_app_key": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewApps(projectScoped(t, attrs)).GetKey(attrs["app_id"], attrs["id"])
		return err
	},
	// An installation on a deleted team reads as team_not_found, a 404 like
	// app_installation_not_found, so this holds whichever went first.
	"appwrite_auth_team_installation": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewTeams(projectScoped(t, attrs)).GetInstallation(attrs["team_id"], attrs["id"])
		return err
	},
	"appwrite_monitor": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewMonitors(projectScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_backup_policy": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewBackups(projectScoped(t, attrs)).GetPolicy(attrs["id"])
		return err
	},
	"appwrite_domain": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewDomains(organizationScoped(t, attrs)).Get(attrs["id"])
		return err
	},
	"appwrite_domain_record": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewDomains(organizationScoped(t, attrs)).GetRecord(attrs["domain_id"], attrs["id"])
		return err
	},
	"appwrite_escalation": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewOrganization(organizationScoped(t, attrs)).GetEscalation(attrs["id"])
		return err
	},
	"appwrite_organization_membership": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewOrganization(organizationScoped(t, attrs)).GetMembership(attrs["id"])
		return err
	},
	"appwrite_organization_installation": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewOrganization(organizationScoped(t, attrs)).GetInstallation(attrs["id"])
		return err
	},
	"appwrite_project_mock_phone": func(t *testing.T, attrs map[string]string) error {
		_, err := appwrite.NewProject(projectScoped(t, attrs)).GetMockPhone(attrs["number"])
		return err
	},
	"appwrite_project_oauth_provider": func(t *testing.T, attrs map[string]string) error {
		// Read raw, as the resource does: the SDK's GetOAuth2Provider cannot
		// decode every provider's response.
		c := projectScoped(t, attrs)
		resp, err := c.Call("GET", "/project/oauth2/"+sdkclient.EncodePath(attrs["provider_id"]), map[string]interface{}{
			"X-Appwrite-Project": c.Config["project"],
		}, map[string]interface{}{})
		if err != nil {
			return err
		}
		body, err := sdkclient.ResponseBody(resp)
		if err != nil {
			return err
		}
		return oauthProviderReset(body)
	},
}

// oauthProviderReset returns errReset when an OAuth2 provider is disabled and
// holds no settings: every flag false, every string other than its ID empty and
// every list empty. prompt is the exception: the reset leaves it to fall back
// to the server's default, which need not be empty.
func oauthProviderReset(body []byte) error {
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		return err
	}
	for key, value := range fields {
		switch v := value.(type) {
		case bool:
			if v {
				return nil
			}
		case string:
			if key != "$id" && v != "" {
				return nil
			}
		case []any:
			if key != "prompt" && len(v) > 0 {
				return nil
			}
		}
	}
	return errReset
}

// resetChecks covers settings resources. Every project has exactly one of each,
// so destroying one cannot delete it; it resets it instead, and the check is
// that the reset took. Each returns nil when the setting is back at its reset
// state, and otherwise an error saying what is still set or why it could not
// be checked.
var resetChecks = map[string]fetchFunc{
	"appwrite_project_smtp": func(t *testing.T, attrs map[string]string) error {
		p, err := appwrite.NewProject(projectScoped(t, attrs)).Get()
		if err != nil {
			return fmt.Errorf("reading the project: %s", common.FormatError(err))
		}
		var set []string
		if p.SmtpEnabled {
			set = append(set, "enabled")
		}
		for name, value := range map[string]string{
			"username":       p.SmtpUsername,
			"sender_email":   p.SmtpSenderEmail,
			"sender_name":    p.SmtpSenderName,
			"reply_to_email": p.SmtpReplyToEmail,
			"reply_to_name":  p.SmtpReplyToName,
		} {
			if value != "" {
				set = append(set, name)
			}
		}
		if len(set) > 0 {
			sort.Strings(set)
			return fmt.Errorf("custom SMTP still has %s set", strings.Join(set, ", "))
		}
		return nil
	},
	"appwrite_project_auth_methods": func(t *testing.T, attrs map[string]string) error {
		project, err := appwrite.NewProject(projectScoped(t, attrs)).Get()
		if err != nil {
			return err
		}
		var disabled []string
		for _, method := range project.AuthMethods {
			if !method.Enabled {
				disabled = append(disabled, method.Id)
			}
		}
		if len(disabled) > 0 {
			return fmt.Errorf("auth methods still disabled: %s", strings.Join(disabled, ", "))
		}
		return nil
	},
	"appwrite_project_ldap": func(t *testing.T, attrs map[string]string) error {
		p, err := appwrite.NewProject(projectScoped(t, attrs)).Get()
		if err != nil {
			return fmt.Errorf("reading the project: %s", common.FormatError(err))
		}
		var set []string
		if p.LdapEnabled {
			set = append(set, "enabled")
		}
		if len(p.LdapHosts) > 0 {
			set = append(set, "hosts")
		}
		for name, value := range map[string]string{
			"base_dn":           p.LdapBaseDn,
			"bind_dn":           p.LdapBindDn,
			"certificate":       p.LdapCertificate,
			"required_group_dn": p.LdapRequiredGroupDn,
			"phone_attribute":   p.LdapPhoneAttribute,
		} {
			if value != "" {
				set = append(set, name)
			}
		}
		if len(set) > 0 {
			sort.Strings(set)
			return fmt.Errorf("LDAP still has %s set", strings.Join(set, ", "))
		}
		return nil
	},
	"appwrite_project_labels": func(t *testing.T, attrs map[string]string) error {
		project, err := appwrite.NewProject(projectScoped(t, attrs)).Get()
		if err != nil {
			return fmt.Errorf("reading the project: %s", common.FormatError(err))
		}
		if len(project.Labels) > 0 {
			return fmt.Errorf("the project still has labels %v", project.Labels)
		}
		return nil
	},
	"appwrite_project_prefs": func(t *testing.T, attrs map[string]string) error {
		prefs, err := appwrite.NewProject(projectScoped(t, attrs)).GetPrefs()
		if err != nil {
			return fmt.Errorf("reading the project's preferences: %s", common.FormatError(err))
		}
		var raw json.RawMessage
		if err := prefs.Decode(&raw); err != nil {
			return err
		}
		if trimmed := strings.TrimSpace(string(raw)); trimmed != "{}" && trimmed != "[]" {
			return fmt.Errorf("the project still has preferences %s", trimmed)
		}
		return nil
	},
	"appwrite_project_auth_policies": func(t *testing.T, attrs map[string]string) error {
		list, err := appwrite.NewProject(projectScoped(t, attrs)).ListPolicies()
		if err != nil {
			return err
		}
		var decoded struct {
			Policies []map[string]any `json:"policies"`
		}
		if err := list.Decode(&decoded); err != nil {
			return err
		}
		var drift []string
		for _, policy := range decoded.Policies {
			id, _ := policy["$id"].(string)
			want, known := newProjectPolicies[id]
			if !known {
				continue
			}
			delete(policy, "$id")
			// The origins passkeys are accepted from follow the project's
			// platforms; the resource does not manage them.
			delete(policy, "origins")
			if !reflect.DeepEqual(policy, want) {
				drift = append(drift, fmt.Sprintf("%s is %v, want %v", id, policy, want))
			}
		}
		if len(drift) > 0 {
			sort.Strings(drift)
			return fmt.Errorf("policies not at their defaults: %s", strings.Join(drift, "; "))
		}
		return nil
	},
}

// newProjectPolicies is GET /project/policies on a project Appwrite 2.2.0 has
// just created, plus the policies later releases added: password-pwned in
// 2.3.0, passkey in 2.4.0, password-rotation in 2.5.0 and deny-realtime-guests
// in 2.7.0. A server without one does not report it, so it is not checked
// there. Numbers are float64 because that is what they decode to.
var newProjectPolicies = map[string]map[string]any{
	"password-dictionary":    {"enabled": false},
	"password-history":       {"total": float64(0)},
	"password-strength":      {"min": float64(8), "uppercase": false, "lowercase": false, "number": false, "symbols": false},
	"password-personal-data": {"enabled": false},
	"password-pwned":         {"enabled": true, "sessions": false, "users": false},
	"password-rotation":      {"enabled": false, "maxAge": float64(31536000)},
	"session-alert":          {"enabled": false},
	"session-duration":       {"duration": float64(31536000)},
	"session-invalidation":   {"enabled": true},
	"session-limit":          {"total": float64(10)},
	"user-limit":             {"total": float64(0)},
	"membership-privacy": {
		"userId": false, "userEmail": false, "userPhone": false,
		"userName": false, "userMFA": false, "userAccessedAt": false,
	},
	"mfa-factors":           {"totp": true, "email": true, "phone": true, "custom": false},
	"deny-aliased-email":    {"enabled": false},
	"deny-disposable-email": {"enabled": false},
	"deny-free-email":       {"enabled": false},
	"deny-corporate-email":  {"enabled": false},
	"deny-realtime-guests":  {"enabled": false},
	"passkey":               {"rpId": ""},
}

const (
	reasonBillable  = "billable; tests skipped in CI"
	reasonCloudOnly = "Cloud-only; tests skipped in CI"
)

// destroyCheckGaps lists resource types with no destroy check, each with the
// reason it is absent. Present so the coverage test can tell a deliberate
// omission from an oversight: a new resource type appears in neither map and
// fails the test, which is the point.
//
// Shrink this list; do not grow it.
var destroyCheckGaps = map[string]string{
	// The console project a test creates is also the scope every other check
	// authenticates against. Checking its absence needs the organization
	// credential rather than the project one, so it takes its own path.
	"appwrite_project": "needs the organization credential, not the project one",
	// Project keys are already covered by their own test asserting the key
	// stops working after destroy, which is a stronger check than absence.
	"appwrite_project_key": "covered by a stronger credential-revocation assertion in its own test",
	// Dedicated database resources provision billable infrastructure and are
	// skipped unless APPWRITE_DEDICATED_DATABASE_TESTS is set, so a check here
	// would never run in CI. Worth adding alongside the first CI run that
	// exercises them.
	"appwrite_postgresql_database":       reasonBillable,
	"appwrite_mysql_database":            reasonBillable,
	"appwrite_mongo_database":            reasonBillable,
	"appwrite_postgresql_backup_policy":  reasonBillable,
	"appwrite_mysql_backup_policy":       reasonBillable,
	"appwrite_mongo_backup_policy":       reasonBillable,
	"appwrite_postgresql_backup_storage": reasonBillable,
	"appwrite_mysql_backup_storage":      reasonBillable,
	"appwrite_mongo_backup_storage":      reasonBillable,
	"appwrite_postgresql_branch":         reasonBillable,
	"appwrite_mysql_branch":              reasonBillable,
	"appwrite_mongo_branch":              reasonBillable,
	"appwrite_postgresql_pooler":         reasonBillable,
	"appwrite_mysql_pooler":              reasonBillable,
	"appwrite_postgresql_extension":      reasonBillable,
	// Destroying these changes nothing on the server by design: the first
	// leaves the registrar nameservers where they are rather than moving the
	// domain's DNS as a side effect, and the second records a check that has
	// no undo. Their ID is the domain's, which outlives them.
	"appwrite_domain_nameservers":              "destroy deliberately leaves the server unchanged",
	"appwrite_domain_nameservers_verification": "destroy deliberately leaves the server unchanged",
	// These are settings of the project rather than objects in it, so there is
	// nothing to find absent: destroy enables the switches the resource
	// managed. Their test asserts that against the server instead.
	"appwrite_project_services":  "destroy enables switches rather than deleting; its test asserts that directly",
	"appwrite_project_protocols": "destroy enables switches rather than deleting; its test asserts that directly",
	// Appwrite has no route a project key can use to remove a custom email
	// template, so destroy warns and leaves it. Its own test asserts the
	// template is still there afterwards, so the behavior is pinned rather
	// than unchecked.
	"appwrite_project_email_template": "destroy cannot remove the template; the API has no route for it",
	// DocumentsDB and VectorsDB are Cloud-only and skipped unless
	// APPWRITE_CLOUD_TESTS is set.
	"appwrite_documentsdb":            reasonCloudOnly,
	"appwrite_documentsdb_collection": reasonCloudOnly,
	"appwrite_documentsdb_index":      reasonCloudOnly,
	"appwrite_documentsdb_document":   reasonCloudOnly,
	"appwrite_vectorsdb":              reasonCloudOnly,
	"appwrite_vectorsdb_collection":   reasonCloudOnly,
	"appwrite_vectorsdb_index":        reasonCloudOnly,
	"appwrite_vectorsdb_document":     reasonCloudOnly,
}

// CheckDestroy returns a destroy check covering every resource left in state.
//
// Types with no registered check are reported rather than passed over. A test
// that silently checks nothing is worse than no test, because it reads as
// coverage.
func CheckDestroy(t *testing.T) func(*terraform.State) error {
	t.Helper()
	return func(state *terraform.State) error {
		if !acceptanceEnabled() {
			return nil
		}

		var problems []string
		var unchecked []string

		for _, ms := range state.Modules {
			for name, rs := range ms.Resources {
				if rs.Primary == nil || rs.Primary.ID == "" {
					continue
				}

				// Only this provider's resources are ours to verify. The echo
				// provider the ephemeral tests use to surface a value into
				// state also leaves a resource behind, and it has no server
				// side to ask about.
				if !strings.HasPrefix(rs.Type, "appwrite_") {
					continue
				}

				if reset, ok := resetChecks[rs.Type]; ok {
					if err := reset(t, rs.Primary.Attributes); err != nil {
						problems = append(problems, fmt.Sprintf("%s was not reset on destroy: %s", name, common.FormatError(err)))
					}
					continue
				}

				fetch, ok := destroyChecks[rs.Type]
				if !ok {
					if _, expected := destroyCheckGaps[rs.Type]; !expected {
						unchecked = append(unchecked, fmt.Sprintf("%s (%s)", name, rs.Type))
					}
					continue
				}

				err := fetch(t, rs.Primary.Attributes)
				switch {
				case err == nil:
					problems = append(problems, fmt.Sprintf("%s still exists on the server after destroy", name))
				case common.IsNotFoundError(err), errors.Is(err, errReset):
					// Gone, or reset, as intended.
				default:
					// Neither present nor provably absent. Reported as a
					// failure: an inconclusive destroy check has to be loud,
					// or a broken credential would read as every resource
					// being cleaned up correctly.
					problems = append(problems, fmt.Sprintf("%s could not be verified as destroyed: %s", name, common.FormatError(err)))
				}
			}
		}

		sort.Strings(problems)
		sort.Strings(unchecked)

		if len(unchecked) > 0 {
			problems = append(problems, fmt.Sprintf(
				"no destroy check is registered for %v; add one to internal/acceptance/destroy.go, or record why not in destroyCheckGaps",
				unchecked,
			))
		}
		if len(problems) > 0 {
			return fmt.Errorf("destroy verification failed:\n  - %s", joinLines(problems))
		}
		return nil
	}
}

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n  - "
		}
		out += l
	}
	return out
}

// projectScoped builds a client for the project the resource instance belongs
// to. project_id is Optional+Computed on every project-scoped resource, so it
// is always in state; the environment is the fallback for the few that predate
// that attribute.
func projectScoped(t *testing.T, attrs map[string]string) sdkclient.Client {
	t.Helper()
	if projectID := attrs["project_id"]; projectID != "" {
		return ClientForProjectID(t, projectID)
	}
	return ProjectClient(t)
}

// organizationScoped builds a client for the organization an organization
// resource belongs to. It authenticates the way the provider does, with the
// organization key and the api_key fallback.
func organizationScoped(t *testing.T, attrs map[string]string) sdkclient.Client {
	t.Helper()
	organizationID := attrs["organization_id"]
	if organizationID == "" {
		organizationID = os.Getenv("APPWRITE_ORGANIZATION_ID")
	}
	key := os.Getenv("APPWRITE_ORGANIZATION_API_KEY")
	if key == "" {
		key = os.Getenv("APPWRITE_API_KEY")
	}
	c := appwrite.NewClient(
		appwrite.WithEndpoint(os.Getenv("APPWRITE_ENDPOINT")),
		appwrite.WithKey(key),
		appwrite.WithProject("console"),
	)
	c.AddHeader("X-Appwrite-Organization", organizationID)
	return c
}
