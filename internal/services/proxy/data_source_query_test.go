package proxy

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The domain lookup's values must be a flat list of strings. A []string
// handed to query.Equal is wrapped as one value, which Appwrite rejects with
// "Query value is invalid for attribute domain".
func TestDomainQuery(t *testing.T) {
	for _, tc := range []struct {
		domain string
		want   []interface{}
	}{
		{"www.example.com", []interface{}{"www.example.com"}},
		{"WWW.Example.com", []interface{}{"WWW.Example.com", "www.example.com"}},
	} {
		var q struct {
			Method    string        `json:"method"`
			Attribute string        `json:"attribute"`
			Values    []interface{} `json:"values"`
		}
		if err := json.Unmarshal([]byte(domainQuery(tc.domain)), &q); err != nil {
			t.Fatalf("%s: decoding query: %v", tc.domain, err)
		}
		if q.Method != "equal" || q.Attribute != "domain" || !reflect.DeepEqual(q.Values, tc.want) {
			t.Errorf("%s: got %s %s %v, want equal domain %v", tc.domain, q.Method, q.Attribute, q.Values, tc.want)
		}
	}
}
