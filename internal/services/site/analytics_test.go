package site

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/sites"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type analyticsRequest struct {
	method, path string
	body         map[string]any
}

// analyticsServer answers every request with a site whose analytics is on,
// and keeps the requests it received.
func analyticsServer(t *testing.T) (*sites.Sites, *[]analyticsRequest) {
	t.Helper()
	var requests []analyticsRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := map[string]any{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		requests = append(requests, analyticsRequest{method: r.Method, path: r.URL.Path, body: body})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"$id": "site-id", "analyticsEnabled": true})
	}))
	t.Cleanup(server.Close)
	client := appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("project-id"))
	return appwrite.NewSites(client), &requests
}

// TestUpdateAnalyticsSendsOnlyAChange checks that analytics has a request of
// its own only when the plan differs from the site. Self-hosted Appwrite has
// no analytics route, so a request for a setting that is not changing would
// fail every apply on Community Edition.
func TestUpdateAnalyticsSendsOnlyAChange(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		current bool
		planned types.Bool
		want    bool
	}{
		"unset":       {current: false, planned: types.BoolNull()},
		"unknown":     {current: true, planned: types.BoolUnknown()},
		"already off": {current: false, planned: types.BoolValue(false)},
		"already on":  {current: true, planned: types.BoolValue(true)},
		"turned on":   {current: false, planned: types.BoolValue(true), want: true},
		"turned off":  {current: true, planned: types.BoolValue(false), want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, requests := analyticsServer(t)
			site := &models.Site{Id: "site-id", AnalyticsEnabled: tc.current}

			got, err := updateAnalytics(client, site, tc.planned)
			if err != nil {
				t.Fatalf("updateAnalytics: %v", err)
			}
			if !tc.want {
				if len(*requests) != 0 || got != site {
					t.Errorf("sent %d requests for an unchanged setting", len(*requests))
				}
				return
			}
			if len(*requests) != 1 {
				t.Fatalf("got %d requests, want 1", len(*requests))
			}
			req := (*requests)[0]
			if req.method != http.MethodPatch || req.path != "/v1/sites/site-id/analytics" {
				t.Errorf("got %s %s, want PATCH /v1/sites/site-id/analytics", req.method, req.path)
			}
			if req.body["enabled"] != tc.planned.ValueBool() {
				t.Errorf("enabled = %v, want %v", req.body["enabled"], tc.planned.ValueBool())
			}
			if got == site {
				t.Error("returned the site as it was before the request")
			}
		})
	}
}

// TestFormatAnalyticsError tells a server without the analytics route apart
// from an Appwrite error, and names the scopes on a scope error.
func TestFormatAnalyticsError(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status      int
		contentType string
		body        string
		want        string
	}{
		"self-hosted": {http.StatusNotFound, "text/html", "<html>Not found</html>", "only on Appwrite Cloud"},
		"missing scope": {http.StatusUnauthorized, "application/json",
			`{"message":"Missing scope (analytics.write).","code":401,"type":"general_unauthorized_scope"}`,
			"sites.write and analytics.write scopes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			t.Cleanup(server.Close)
			client := appwrite.NewSites(appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("p")))

			_, err := client.UpdateAnalytics("site-id", true)
			if err == nil {
				t.Fatal("expected an error")
			}
			if got := formatAnalyticsError(err); !strings.Contains(got, tc.want) {
				t.Errorf("formatAnalyticsError = %q, want it to contain %q", got, tc.want)
			}
		})
	}
}
