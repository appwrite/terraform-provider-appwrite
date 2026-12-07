package project

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// createWithConfig and updateWithConfig pass a configuration as well as a
// plan, for resources that read a write-only argument from it.
func (c *crud) createWithConfig(plan, config any) (tfsdk.State, string) {
	resp := &resource.CreateResponse{State: tfsdk.State{Schema: c.schema.Schema}}
	c.resource.Create(context.Background(), resource.CreateRequest{Plan: c.plan(plan), Config: c.config(config)}, resp)
	return resp.State, diagnosticsText(resp.Diagnostics.Errors())
}

func (c *crud) updateWithConfig(prior, plan, config any) (tfsdk.State, string) {
	resp := &resource.UpdateResponse{State: c.state(prior)}
	c.resource.Update(context.Background(), resource.UpdateRequest{Plan: c.plan(plan), State: c.state(prior), Config: c.config(config)}, resp)
	return resp.State, diagnosticsText(resp.Diagnostics.Errors())
}

func (c *crud) config(model any) tfsdk.Config {
	c.t.Helper()
	plan := c.plan(model)
	return tfsdk.Config(plan)
}

// ldapPlan is a plan with every default filled in, as Terraform would plan
// it, for a directory at ldap.example.com.
func ldapPlan(t *testing.T, hosts ...string) ldapResourceModel {
	t.Helper()
	list, diags := types.ListValueFrom(context.Background(), types.StringType, hosts)
	if diags.HasError() {
		t.Fatalf("hosts: %v", diags)
	}
	return ldapResourceModel{
		ID:                    types.StringUnknown(),
		ProjectID:             types.StringUnknown(),
		Enabled:               types.BoolValue(true),
		Hosts:                 list,
		Port:                  types.Int64Value(ldapPortLDAPS),
		Encryption:            types.StringValue(ldapEncryptionLDAPS),
		Verification:          types.BoolValue(true),
		Certificate:           types.StringNull(),
		Timeout:               types.Int64Value(defaultLDAPTimeout),
		BaseDN:                types.StringValue("ou=people,dc=example,dc=com"),
		BindDN:                types.StringValue("cn=appwrite,dc=example,dc=com"),
		BindPasswordWO:        types.StringNull(),
		BindPasswordWOVersion: types.Int64Value(1),
		UserFilter:            types.StringValue(defaultLDAPUserFilter),
		RequiredGroupDN:       types.StringNull(),
		IDAttribute:           types.StringValue(defaultLDAPIDAttribute),
		EmailAttribute:        types.StringValue(defaultLDAPEmailAttribute),
		NameAttribute:         types.StringValue(defaultLDAPNameAttribute),
		PhoneAttribute:        types.StringNull(),
	}
}

// withPassword is the configuration of a plan: the same values, plus the
// write-only password the plan never holds.
func withPassword(m ldapResourceModel, password string) ldapResourceModel {
	m.BindPasswordWO = types.StringValue(password)
	return m
}

func TestLDAPRoutes(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewLDAPResource(), testClients(server.URL))

	plan := ldapPlan(t, "ldap.example.com")
	state, errText := c.createWithConfig(plan, withPassword(plan, "secret"))
	if errText != "" {
		t.Fatalf("create: %s", errText)
	}
	checkWrites(t, fake.writes(), []authRequest{{http.MethodPatch, "/v1/project/ldap", map[string]any{
		"enabled": true, "hosts": []any{"ldap.example.com"}, "port": 636.0, "encryption": "ldaps",
		"verification": true, "certificate": "", "timeout": 10.0, "baseDn": "ou=people,dc=example,dc=com",
		"bindDn": "cn=appwrite,dc=example,dc=com", "bindPassword": "secret", "userFilter": "(uid={username})",
		"requiredGroupDn": "", "idAttribute": "entryUUID", "emailAttribute": "mail", "nameAttribute": "cn",
		"phoneAttribute": "",
	}}})

	refreshed, _ := c.read(state)
	sameState(t, "refresh", refreshed, state)
	// The import has no version to compare, so it is the only difference.
	imported := c.imported(fakeProjectID)
	var importedModel ldapResourceModel
	imported.Get(context.Background(), &importedModel)
	importedModel.BindPasswordWOVersion = types.Int64Value(1)
	sameState(t, "import", c.state(importedModel), state)

	// Moving to another host resends the password, which the route asks for
	// once one is stored.
	var created ldapResourceModel
	state.Get(context.Background(), &created)
	moved := ldapPlan(t, "ldap2.example.com", "ldap.example.com")
	moved.Encryption = types.StringValue(ldapEncryptionStartTLS)
	moved.Port = types.Int64Value(ldapPortLDAP)
	fake.resetRequests()
	state, errText = c.updateWithConfig(created, moved, withPassword(moved, "secret"))
	if errText != "" {
		t.Fatalf("update: %s", errText)
	}
	if got := fake.writes()[0].body["bindPassword"]; got != "secret" {
		t.Errorf("update sent bindPassword %v, want the configured one", got)
	}

	// Destroy disables LDAP and clears what it can, the password included.
	fake.resetRequests()
	c.delete(state)
	checkWrites(t, fake.writes(), []authRequest{{http.MethodPatch, "/v1/project/ldap", map[string]any{
		"enabled": false, "hosts": []any{}, "port": 636.0, "encryption": "ldaps", "verification": true,
		"certificate": "", "timeout": 10.0, "baseDn": "", "bindDn": "", "bindPassword": "", "userFilter": "",
		"requiredGroupDn": "", "idAttribute": "entryUUID", "emailAttribute": "mail", "nameAttribute": "cn",
		"phoneAttribute": "",
	}}})
	if fake.ldapEnabled || fake.bindPassword != "" {
		t.Errorf("after destroy: enabled %t, password %q; want disabled with no password", fake.ldapEnabled, fake.bindPassword)
	}
	if _, exists := c.read(state); exists {
		t.Error("read after destroy kept the resource")
	}
}

func TestLDAPWithoutAddon(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	fake.ldapAddon = false
	c := newCRUD(t, NewLDAPResource(), testClients(server.URL))

	plan := ldapPlan(t, "ldap.example.com")
	if _, errText := c.createWithConfig(plan, plan); !strings.Contains(errText, "LDAP add-on") {
		t.Errorf("create error %q, want the add-on named", errText)
	}

	// Saved disabled, the configuration needs no add-on.
	plan.Enabled = types.BoolValue(false)
	if _, errText := c.createWithConfig(plan, plan); errText != "" {
		t.Errorf("create disabled: %s", errText)
	}
}

func TestDefaultLDAPPort(t *testing.T) {
	t.Parallel()
	for encryption, want := range map[string]int64{
		ldapEncryptionLDAPS: 636, ldapEncryptionStartTLS: 389, ldapEncryptionNone: 389,
	} {
		if got := defaultLDAPPort(encryption); got != want {
			t.Errorf("defaultLDAPPort(%s) = %d, want %d", encryption, got, want)
		}
	}
}

// Without a port in the configuration, the plan holds the encryption's
// default rather than an unknown, so removing a port sends the default.
func TestLDAPPlansDefaultPort(t *testing.T) {
	t.Parallel()
	c := newCRUD(t, NewLDAPResource(), testClients("http://unused"))
	modifier, ok := c.resource.(resource.ResourceWithModifyPlan)
	if !ok {
		t.Fatal("no ModifyPlan")
	}

	for _, tc := range []struct {
		encryption string
		configured types.Int64
		want       int64
	}{
		{ldapEncryptionLDAPS, types.Int64Null(), 636},
		{ldapEncryptionStartTLS, types.Int64Null(), 389},
		{ldapEncryptionNone, types.Int64Value(1389), 1389},
	} {
		config := ldapPlan(t, "ldap.example.com")
		config.Encryption = types.StringValue(tc.encryption)
		config.Port = tc.configured
		plan := config
		if tc.configured.IsNull() {
			plan.Port = types.Int64Unknown()
		}
		resp := &resource.ModifyPlanResponse{Plan: c.plan(plan)}
		modifier.ModifyPlan(context.Background(), resource.ModifyPlanRequest{
			Config: c.config(config), Plan: c.plan(plan), State: tfsdk.State{Schema: c.schema.Schema, Raw: c.plan(plan).Raw.Copy()},
		}, resp)
		if resp.Diagnostics.HasError() {
			t.Fatalf("%s: %v", tc.encryption, resp.Diagnostics)
		}
		var got ldapResourceModel
		resp.Plan.Get(context.Background(), &got)
		if got.Port.ValueInt64() != tc.want {
			t.Errorf("%s with port %s: planned %s, want %d", tc.encryption, tc.configured, got.Port, tc.want)
		}
	}
}
