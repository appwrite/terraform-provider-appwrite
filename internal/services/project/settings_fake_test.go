package project

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeProjectServer stands in for the project routes the labels and prefs
// resources use, with the behavior of their Appwrite 2.7.5 controllers:
//
//   - PUT /project/labels drops duplicate labels and keeps the order;
//   - PUT /project/prefs stores the object as given. A body holding {} keeps
//     it as an object, which the route's validator refuses, while [] reaches
//     it as an empty array and empties the preferences. A response that is
//     empty at the top level is sent as {}.
//
// It records every request.
type fakeProjectServer struct {
	t *testing.T

	mu       sync.Mutex
	requests []authRequest
	labels   []string
	prefs    map[string]any
}

func newFakeProjectServer(t *testing.T) (*fakeProjectServer, *httptest.Server) {
	t.Helper()
	f := &fakeProjectServer{t: t, labels: []string{}, prefs: map[string]any{}}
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

	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		f.fail(w, http.StatusNotFound, "general_route_not_found")
	}
}

func (f *fakeProjectServer) project() map[string]any {
	return map[string]any{"$id": fakeProjectID, "name": "Fake", "labels": f.labels}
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
