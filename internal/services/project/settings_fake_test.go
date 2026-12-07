package project

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// fakeProjectServer stands in for the project routes the labels, prefs, LDAP
// and environment resources use, with the behavior of their controllers in
// Appwrite 2.7.5 and, for LDAP and environments, Appwrite Cloud:
//
//   - PUT /project/labels drops duplicate labels and keeps the order;
//   - PUT /project/prefs stores the object as given. A body holding {} keeps
//     it as an object, which the route's validator refuses, while [] reaches
//     it as an empty array and empties the preferences. A response that is
//     empty at the top level is sent as {};
//   - PATCH /project/ldap keeps the stored value of every field it is not
//     sent, refuses a change to how the directory is reached without the
//     bind password once one is stored, and refuses to enable LDAP without
//     the add-on, hosts or a base DN. GET /project reports a port of 0 as the
//     encryption's default and an empty user filter as the default filter;
//   - POST /project/environments refuses an ID the project already uses, and
//     creates the environment before it queues the copy of the project, so a
//     copy that cannot be queued fails the request but leaves the
//     environment.
//
// It records every request.
type fakeProjectServer struct {
	t *testing.T

	mu       sync.Mutex
	requests []authRequest
	labels   []string
	prefs    map[string]any

	ldap         map[string]any
	ldapEnabled  bool
	ldapAddon    bool
	bindPassword string

	environments map[string]map[string]any
	failCopy     bool
	// failCreate fails an environment create with a server error before
	// anything is created, as a transient fault would.
	failCreate bool
}

func newFakeProjectServer(t *testing.T) (*fakeProjectServer, *httptest.Server) {
	t.Helper()
	f := &fakeProjectServer{t: t, labels: []string{}, prefs: map[string]any{}, ldap: map[string]any{}, ldapAddon: true,
		environments: map[string]map[string]any{}}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	return f, server
}

// writes returns the requests that changed something, in order.
func (f *fakeProjectServer) writes() []authRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var writes []authRequest
	for _, r := range f.requests {
		if r.method != http.MethodGet {
			writes = append(writes, r)
		}
	}
	return writes
}

func (f *fakeProjectServer) resetRequests() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = nil
}

func (f *fakeProjectServer) serve(w http.ResponseWriter, r *http.Request) {
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, authRequest{method: r.Method, path: r.URL.EscapedPath(), body: body})

	path := strings.TrimPrefix(r.URL.Path, "/v1")
	switch {
	case r.Method == http.MethodGet && path == "/project":
		f.respond(w, http.StatusOK, f.project())

	case r.Method == http.MethodPut && path == "/project/labels":
		labels, ok := body["labels"].([]any)
		if !ok {
			f.fail(w, http.StatusBadRequest, "general_argument_invalid")
			return
		}
		seen := map[string]bool{}
		f.labels = []string{}
		for _, label := range labels {
			s, _ := label.(string)
			if !seen[s] {
				seen[s] = true
				f.labels = append(f.labels, s)
			}
		}
		f.respond(w, http.StatusOK, f.project())

	case r.Method == http.MethodGet && path == "/project/prefs":
		f.respond(w, http.StatusOK, f.encodedPrefs())

	case r.Method == http.MethodPut && path == "/project/prefs":
		switch prefs := body["prefs"].(type) {
		case map[string]any:
			if len(prefs) == 0 {
				f.fail(w, http.StatusBadRequest, "general_argument_invalid")
				return
			}
			f.prefs = prefs
		case []any:
			if len(prefs) != 0 {
				f.fail(w, http.StatusBadRequest, "general_argument_invalid")
				return
			}
			f.prefs = map[string]any{}
		default:
			f.fail(w, http.StatusBadRequest, "general_argument_invalid")
			return
		}
		f.respond(w, http.StatusOK, f.encodedPrefs())

	case r.Method == http.MethodPatch && path == "/project/ldap":
		f.updateLDAP(w, body)

	case r.Method == http.MethodPost && path == "/project/environments":
		if f.failCreate {
			f.fail(w, http.StatusInternalServerError, "general_server_error")
			return
		}
		environmentID, _ := body["environmentId"].(string)
		if _, exists := f.environments[environmentID]; exists {
			f.fail(w, http.StatusConflict, "project_environment_already_exists")
			return
		}
		f.environments[environmentID] = map[string]any{
			"$id": environmentID, "projectId": fakeProjectID, "name": body["name"],
			"$createdAt": "2026-01-01T00:00:00.000+00:00", "$updatedAt": "2026-01-01T00:00:00.000+00:00",
		}
		if resources, _ := body["resources"].([]any); len(resources) > 0 && f.failCopy {
			f.fail(w, http.StatusInternalServerError, "general_server_error")
			return
		}
		f.respond(w, http.StatusCreated, f.environments[environmentID])

	case strings.HasPrefix(path, "/project/environments/"):
		environmentID := strings.TrimPrefix(path, "/project/environments/")
		environment, exists := f.environments[environmentID]
		if !exists {
			f.fail(w, http.StatusNotFound, "project_environment_not_found")
			return
		}
		switch r.Method {
		case http.MethodGet:
			f.respond(w, http.StatusOK, environment)
		case http.MethodPatch:
			environment["name"] = body["name"]
			environment["$updatedAt"] = "2026-01-02T00:00:00.000+00:00"
			f.respond(w, http.StatusOK, environment)
		case http.MethodDelete:
			delete(f.environments, environmentID)
			w.WriteHeader(http.StatusNoContent)
		}

	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		f.fail(w, http.StatusNotFound, "general_route_not_found")
	}
}

// ldapServerFields are the settings that say how the directory is reached.
var ldapServerFields = []string{"hosts", "port", "encryption", "verification", "certificate", "bindDn"}

func (f *fakeProjectServer) updateLDAP(w http.ResponseWriter, body map[string]any) {
	if password, sent := body["bindPassword"]; !sent || password == nil {
		for _, field := range ldapServerFields {
			if value, sent := body[field]; sent && !reflect.DeepEqual(value, f.ldap[field]) && f.bindPassword != "" {
				f.fail(w, http.StatusBadRequest, "general_argument_invalid")
				return
			}
		}
	}
	updated := copyFields(f.ldap)
	for key, value := range body {
		if key != "enabled" && key != "bindPassword" && value != nil {
			updated[key] = value
		}
	}
	enabled := f.ldapEnabled
	if value, sent := body["enabled"].(bool); sent {
		enabled = value
	}
	if enabled {
		if !f.ldapAddon {
			f.fail(w, http.StatusForbidden, "ldap_addon_required")
			return
		}
		hosts, _ := updated["hosts"].([]any)
		if len(hosts) == 0 || updated["baseDn"] == "" || updated["baseDn"] == nil {
			f.fail(w, http.StatusBadRequest, "project_ldap_config_invalid")
			return
		}
	}
	f.ldap = updated
	f.ldapEnabled = enabled
	if password, ok := body["bindPassword"].(string); ok {
		f.bindPassword = password
	}
	f.respond(w, http.StatusOK, f.project())
}

func (f *fakeProjectServer) project() map[string]any {
	project := map[string]any{"$id": fakeProjectID, "name": "Fake", "labels": f.labels}
	addLDAPFields(project, f.ldap, f.ldapEnabled)
	return project
}

// addLDAPFields adds the LDAP settings to a project response the way Appwrite
// reports them: stored values, or the defaults for those never set. Both fake
// servers use it, so the LDAP resource reads the same from either.
func addLDAPFields(project, ldap map[string]any, enabled bool) {
	stored := func(key string, def any) any {
		if value, ok := ldap[key]; ok {
			return value
		}
		return def
	}
	encryption := stored("encryption", "ldaps")
	port := stored("port", 0.0)
	if port == 0.0 {
		port = 389.0
		if encryption == "ldaps" {
			port = 636.0
		}
	}
	userFilter := stored("userFilter", "")
	if userFilter == "" {
		userFilter = "(uid={username})"
	}
	project["ldapEnabled"] = enabled
	project["ldapHosts"] = stored("hosts", []any{})
	project["ldapPort"] = port
	project["ldapEncryption"] = encryption
	project["ldapVerification"] = stored("verification", true)
	project["ldapCertificate"] = stored("certificate", "")
	project["ldapTimeout"] = stored("timeout", 10.0)
	project["ldapBaseDn"] = stored("baseDn", "")
	project["ldapBindDn"] = stored("bindDn", "")
	project["ldapBindPassword"] = ""
	project["ldapUserFilter"] = userFilter
	project["ldapRequiredGroupDn"] = stored("requiredGroupDn", "")
	project["ldapIdAttribute"] = stored("idAttribute", "entryUUID")
	project["ldapEmailAttribute"] = stored("emailAttribute", "mail")
	project["ldapNameAttribute"] = stored("nameAttribute", "cn")
	project["ldapPhoneAttribute"] = stored("phoneAttribute", "")
}

func (f *fakeProjectServer) encodedPrefs() any {
	return f.prefs
}

func (f *fakeProjectServer) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (f *fakeProjectServer) fail(w http.ResponseWriter, status int, errorType string) {
	f.respond(w, status, map[string]any{"message": errorType, "code": status, "type": errorType})
}
