package project

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

type keyRequest struct {
	method, path, project, organization, key string
	body                                     map[string]any
}

// keyServer answers only the organization's project key routes, the way
// Appwrite does: the project-scoped /v1/project/keys routes refuse an
// organization key. It keeps every request it received.
func keyServer(t *testing.T) (*httptest.Server, func() []keyRequest) {
	t.Helper()

	var mu sync.Mutex
	var requests []keyRequest
	stored := map[string]any{
		"$id":        "key-id",
		"$createdAt": "2026-11-19T00:00:00.000+00:00",
		"$updatedAt": "2026-11-19T00:00:00.000+00:00",
		"name":       "stored",
		"expire":     "",
		"scopes":     []string{"users.read"},
		"secret":     "",
		"accessedAt": "",
		"sdks":       []string{},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, keyRequest{
			method:       r.Method,
			path:         r.URL.Path,
			project:      r.Header.Get("X-Appwrite-Project"),
			organization: r.Header.Get("X-Appwrite-Organization"),
			key:          r.Header.Get("X-Appwrite-Key"),
			body:         body,
		})

		if r.URL.Path != "/v1/organization/projects/project-id/keys/key-id" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"message": "Organization API keys can only be used with the console project.",
				"code":    401,
				"type":    "general_unauthorized_scope",
			})
			return
		}
		switch r.Method {
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodPut:
			stored["name"] = body["name"]
			stored["scopes"] = body["scopes"]
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(stored)
	}))
	t.Cleanup(server.Close)
	return server, func() []keyRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]keyRequest(nil), requests...)
	}
}

// TestProjectKeyOrganizationRoutes reads, updates and deletes a key through the
// resource and checks that every call goes to the organization's console route
// for the key, with the organization key and the console project.
func TestProjectKeyOrganizationRoutes(t *testing.T) {
	t.Parallel()

	server, requests := keyServer(t)
	clients := &common.AppwriteClients{
		BaseOptions: []client.ClientOption{
			appwrite.WithEndpoint(server.URL + "/v1"),
		},
		OrganizationBaseOptions: []client.ClientOption{
			appwrite.WithEndpoint(server.URL + "/v1"),
			appwrite.WithKey("organization_org-key"),
		},
		OrganizationCredentialType: common.CredentialTypeOrganization,
		OrganizationID:             "org-id",
	}
	c := newCRUD(t, NewKeyResource(), clients)
	ctx := context.Background()

	scopes := func(values ...string) types.Set {
		set, diags := types.SetValueFrom(ctx, types.StringType, values)
		if diags.HasError() {
			t.Fatalf("scopes: %v", diags)
		}
		return set
	}
	model := keyResourceModel{
		ID:             types.StringValue("key-id"),
		Name:           types.StringValue("stored"),
		Scopes:         scopes("users.read"),
		Expire:         types.StringNull(),
		Secret:         types.StringNull(),
		AccessedAt:     types.StringNull(),
		SDKs:           types.SetNull(types.StringType),
		CreatedAt:      types.StringNull(),
		UpdatedAt:      types.StringNull(),
		ProjectID:      types.StringValue("project-id"),
		OrganizationID: types.StringNull(),
	}

	read, ok := c.read(c.state(model))
	if !ok {
		t.Fatal("read removed the key")
	}
	var got keyResourceModel
	if diags := read.Get(ctx, &got); diags.HasError() {
		t.Fatalf("read state: %v", diags)
	}
	if got.Name.ValueString() != "stored" || got.OrganizationID.ValueString() != "org-id" {
		t.Errorf("read: name %s, organization %s", got.Name, got.OrganizationID)
	}

	planned := got
	planned.Name = types.StringValue("updated")
	planned.Scopes = scopes("users.read", "subscribers.read")
	updated, errText := c.update(got, planned)
	if errText != "" {
		t.Fatalf("update: %s", errText)
	}
	if diags := updated.Get(ctx, &got); diags.HasError() {
		t.Fatalf("update state: %v", diags)
	}
	if got.Name.ValueString() != "updated" || len(got.Scopes.Elements()) != 2 {
		t.Errorf("update: name %s, scopes %s", got.Name, got.Scopes)
	}

	c.delete(updated)

	want := []string{http.MethodGet, http.MethodPut, http.MethodDelete}
	sent := requests()
	if len(sent) != len(want) {
		t.Fatalf("sent %d requests, want %d: %+v", len(sent), len(want), sent)
	}
	for n, request := range sent {
		if request.method != want[n] || request.path != "/v1/organization/projects/project-id/keys/key-id" {
			t.Errorf("request %d: %s %s, want %s on the organization route", n, request.method, request.path, want[n])
		}
		if request.project != "console" || request.organization != "org-id" || request.key != "organization_org-key" {
			t.Errorf("request %d: project %q, organization %q, key %q", n, request.project, request.organization, request.key)
		}
	}
	body := sent[1].body
	if sentScopes, ok := body["scopes"].([]any); !ok || body["name"] != "updated" || len(sentScopes) != 2 {
		t.Errorf("update sent %v", body)
	}
}

// TestProjectKeyScopeGuidance checks that a missing-scope error names the
// scopes the organization's key routes check, not the project-scoped
// keys.read and keys.write.
func TestProjectKeyScopeGuidance(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": "Organization key missing scope (organization.projects.keys.read)",
			"code":    401,
			"type":    "general_unauthorized_scope",
		})
	}))
	t.Cleanup(server.Close)

	clients := &common.AppwriteClients{
		OrganizationBaseOptions: []client.ClientOption{
			appwrite.WithEndpoint(server.URL + "/v1"),
			appwrite.WithKey("organization_org-key"),
		},
		OrganizationCredentialType: common.CredentialTypeOrganization,
		OrganizationID:             "org-id",
	}
	c := newCRUD(t, NewKeyResource(), clients)
	state := c.state(keyResourceModel{
		ID:             types.StringValue("key-id"),
		Name:           types.StringValue("stored"),
		Scopes:         types.SetNull(types.StringType),
		Expire:         types.StringNull(),
		Secret:         types.StringNull(),
		AccessedAt:     types.StringNull(),
		SDKs:           types.SetNull(types.StringType),
		CreatedAt:      types.StringNull(),
		UpdatedAt:      types.StringNull(),
		ProjectID:      types.StringValue("project-id"),
		OrganizationID: types.StringNull(),
	})

	resp := &resource.ReadResponse{State: state}
	c.resource.Read(context.Background(), resource.ReadRequest{State: state}, resp)
	text := diagnosticsText(resp.Diagnostics.Errors())
	for _, scope := range []string{"organization.projects.keys.read", "organization.projects.keys.write"} {
		if !strings.Contains(text, scope) {
			t.Errorf("guidance does not name %s: %s", scope, text)
		}
	}
	if strings.Contains(text, " keys.read") || strings.Contains(text, " keys.write") {
		t.Errorf("guidance still names the project-scoped scopes: %s", text)
	}
}
