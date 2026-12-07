package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type capturedRequest struct {
	method string
	path   string
	body   map[string]any
}

// scriptedServer answers every request with body and keeps the requests it
// received.
func scriptedServer(t *testing.T, body string) (*apps.Apps, *[]capturedRequest) {
	t.Helper()

	var requests []capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var decoded map[string]any
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Errorf("decoding request body %s: %v", raw, err)
			}
		}
		requests = append(requests, capturedRequest{method: r.Method, path: r.URL.Path, body: decoded})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)

	return appwrite.NewApps(appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("project"))), &requests
}

const appJSON = `{"$id":"app-id","name":"App","type":"confidential","enabled":true,"redirectUris":["https://example.com/callback"]}`

// emptyFields is a plan that leaves every optional argument at its default.
func emptyFields() appFields {
	return appFields{
		name:                   "App",
		appType:                typeConfidential,
		enabled:                true,
		redirectURIs:           []string{"https://example.com/callback"},
		postLogoutRedirectURIs: []string{},
		contacts:               []string{},
		tags:                   []string{},
		images:                 []string{},
		labels:                 []string{},
		installationScopes:     []string{},
	}
}

// TestUpdateAppSendsEverySetting pins the update body. The route replaces the
// whole app, so an argument left out would be reset to its default: every
// setting has to be sent, empty ones included, and arrays as [] rather than
// null.
func TestUpdateAppSendsEverySetting(t *testing.T) {
	t.Parallel()

	client, requests := scriptedServer(t, appJSON)
	if _, err := updateApp(client, "app-id", emptyFields()); err != nil {
		t.Fatalf("updateApp: %v", err)
	}
	if len(*requests) != 1 {
		t.Fatalf("got %d requests, want 1", len(*requests))
	}
	got := (*requests)[0]
	if got.method != http.MethodPut || got.path != "/v1/apps/app-id" {
		t.Fatalf("got %s %s, want PUT /v1/apps/app-id", got.method, got.path)
	}
	want := map[string]any{
		"name":                    "App",
		"type":                    "confidential",
		"enabled":                 true,
		"redirectUris":            []any{"https://example.com/callback"},
		"postLogoutRedirectUris":  []any{},
		"deviceFlow":              false,
		"description":             "",
		"tagline":                 "",
		"clientUri":               "",
		"logoUri":                 "",
		"privacyPolicyUrl":        "",
		"termsUrl":                "",
		"supportUrl":              "",
		"dataDeletionUrl":         "",
		"contacts":                []any{},
		"tags":                    []any{},
		"images":                  []any{},
		"installationScopes":      []any{},
		"installationRedirectUrl": "",
	}
	if !reflect.DeepEqual(got.body, want) {
		t.Errorf("update body:\n got %v\nwant %v", got.body, want)
	}
}

// TestCreateAppBody checks the create body: the team is sent only when one is
// configured, since an empty teamId fails the route's ID validation, and
// labels and installation settings are not sent at all, as the route does not
// take them.
func TestCreateAppBody(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		teamID   string
		wantTeam bool
	}{
		{name: "no team"},
		{name: "team", teamID: "team-id", wantTeam: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			client, requests := scriptedServer(t, appJSON)
			f := emptyFields()
			f.teamID = tc.teamID
			f.labels = []string{"internal"}
			f.installationScopes = []string{"teams.read"}
			if _, err := createApp(client, "app-id", f); err != nil {
				t.Fatalf("createApp: %v", err)
			}
			got := (*requests)[0]
			if got.method != http.MethodPost || got.path != "/v1/apps" {
				t.Fatalf("got %s %s, want POST /v1/apps", got.method, got.path)
			}
			if got.body["appId"] != "app-id" {
				t.Errorf("appId = %v, want app-id", got.body["appId"])
			}
			teamID, sent := got.body["teamId"]
			if sent != tc.wantTeam || (sent && teamID != tc.teamID) {
				t.Errorf("teamId = %v (sent %t), want %q (sent %t)", teamID, sent, tc.teamID, tc.wantTeam)
			}
			for _, key := range []string{"labels", "installationScopes", "installationRedirectUrl"} {
				if _, sent := got.body[key]; sent {
					t.Errorf("%s sent to the create route, which does not take it", key)
				}
			}
			if contacts, ok := got.body["contacts"].([]any); !ok || len(contacts) != 0 {
				t.Errorf("contacts = %#v, want []", got.body["contacts"])
			}
		})
	}
}

func TestConfigurableLabels(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		in, want []string
	}{
		{in: nil, want: []string{}},
		{in: []string{"internal"}, want: []string{"internal"}},
		{in: []string{"oauth-dcr"}, want: []string{}},
		{in: []string{"a", "oauth-dcr", "b"}, want: []string{"a", "b"}},
	} {
		if got := configurableLabels(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("configurableLabels(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// TestMapCredentialKeepsSecret checks that a read sending no secret, as every
// read of a client secret does, keeps the one in state, and that one sending a
// secret replaces it.
func TestMapCredentialKeepsSecret(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		prior types.String
		sent  string
		want  types.String
	}{
		{name: "kept", prior: types.StringValue("plaintext"), want: types.StringValue("plaintext")},
		{name: "imported", prior: types.StringNull(), want: types.StringNull()},
		{name: "unknown", prior: types.StringUnknown(), want: types.StringNull()},
		{name: "sent", prior: types.StringNull(), sent: "plaintext", want: types.StringValue("plaintext")},
		{name: "replaced", prior: types.StringValue("stale"), sent: "plaintext", want: types.StringValue("plaintext")},
	} {
		model := credentialResourceModel{Secret: tc.prior}
		mapCredentialToState(credential{id: "id", appID: "app", secret: tc.sent, hint: "intext"}, &model)
		if !model.Secret.Equal(tc.want) {
			t.Errorf("%s: secret = %s, want %s", tc.name, model.Secret, tc.want)
		}
		if model.Hint.ValueString() != "intext" || model.AppID.ValueString() != "app" {
			t.Errorf("%s: hint %s, app_id %s not copied", tc.name, model.Hint, model.AppID)
		}
	}
}

func TestImportParts(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		id        string
		names     []string
		wantScope string
		wantParts []string
		wantErr   bool
	}{
		{id: "app", names: []string{"id"}, wantParts: []string{"app"}},
		{id: "project/app", names: []string{"id"}, wantScope: "project", wantParts: []string{"app"}},
		{id: "app/secret", names: []string{"app_id", "id"}, wantParts: []string{"app", "secret"}},
		{id: "project/app/secret", names: []string{"app_id", "id"}, wantScope: "project", wantParts: []string{"app", "secret"}},
		{id: "", names: []string{"id"}, wantErr: true},
		{id: "project/", names: []string{"id"}, wantErr: true},
		{id: "a/b/c", names: []string{"id"}, wantErr: true},
		{id: "secret", names: []string{"app_id", "id"}, wantErr: true},
		{id: "a/b/c/d", names: []string{"app_id", "id"}, wantErr: true},
	} {
		scope, parts, err := importParts(tc.id, "project_id", tc.names...)
		if tc.wantErr {
			if err == nil {
				t.Errorf("importParts(%q, %v) = %q, %v; want an error", tc.id, tc.names, scope, parts)
			}
			continue
		}
		if err != nil {
			t.Errorf("importParts(%q, %v): %v", tc.id, tc.names, err)
			continue
		}
		if scope != tc.wantScope || !reflect.DeepEqual(parts, tc.wantParts) {
			t.Errorf("importParts(%q, %v) = %q, %v; want %q, %v", tc.id, tc.names, scope, parts, tc.wantScope, tc.wantParts)
		}
	}
}
