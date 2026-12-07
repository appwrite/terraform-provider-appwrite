package domain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// When the ID derived from the name misses, the data source falls back to a
// query on the name. Its values must be a flat list of strings: a nested list
// is refused by Appwrite as an invalid query value.
func TestFindDomainByNameQueriesFlatValues(t *testing.T) {
	t.Parallel()

	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/v1/domains" {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 404, "type": "domain_not_found", "message": "not found"})
			return
		}
		// The SDK sends each query as queries[0], queries[1] and so on.
		for key, values := range r.URL.Query() {
			if strings.HasPrefix(key, "queries[") {
				queries = append(queries, values...)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total": 0, "domains": []any{}})
	}))
	t.Cleanup(server.Close)

	found, err := findDomainByName(testDomainsClient(server.URL), "org", "Example.com")
	if err != nil || found != nil {
		t.Fatalf("findDomainByName = %v, %v; want nil, nil", found, err)
	}

	var domainValues []interface{}
	for _, raw := range queries {
		var q struct {
			Attribute string        `json:"attribute"`
			Values    []interface{} `json:"values"`
		}
		if err := json.Unmarshal([]byte(raw), &q); err != nil {
			t.Fatalf("decoding query %s: %v", raw, err)
		}
		if q.Attribute == "domain" {
			domainValues = q.Values
		}
	}
	if want := []interface{}{"Example.com", "example.com"}; !reflect.DeepEqual(domainValues, want) {
		t.Errorf("domain query values %v, want %v (queries: %s)", domainValues, want, strings.Join(queries, " "))
	}
}
