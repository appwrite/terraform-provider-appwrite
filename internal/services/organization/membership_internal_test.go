package organization

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/client"
	"github.com/appwrite/sdk-for-go/v7/models"
	sdkorganization "github.com/appwrite/sdk-for-go/v7/organization"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type capturedRequest struct {
	method       string
	path         string
	query        string
	body         string
	organization string
}

type scripted struct {
	status int
	body   string
}

// scriptedServer answers each request with the response registered for its
// method and path, and keeps the requests it received.
func scriptedServer(t *testing.T, responses map[string]scripted) (*sdkorganization.Organization, *[]capturedRequest) {
	t.Helper()

	var requests []capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, capturedRequest{
			method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, body: string(body),
			organization: r.Header.Get("X-Appwrite-Organization"),
		})

		response, ok := responses[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotImplemented)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if response.status != 0 {
			w.WriteHeader(response.status)
		}
		_, _ = io.WriteString(w, response.body)
	}))
	t.Cleanup(server.Close)

	c := appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("console"))
	c.AddHeader("X-Appwrite-Organization", "org-id")
	return appwrite.NewOrganization(c), &requests
}

const membershipJSON = `{"$id":"membership-id","teamId":"org-id","userId":"user-id","roles":["developer"],"confirm":true}`

// TestCreateMembershipBody checks what reaches the server for each way of
// naming the member. Only the identifier configured is sent, url never is,
// and an empty role set is sent as [] rather than null, which the server
// rejects.
func TestCreateMembershipBody(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		plan  membershipResourceModel
		roles []string
		want  map[string]any
	}{
		{
			name:  "user_id",
			plan:  membershipResourceModel{UserID: types.StringValue("user-id")},
			roles: []string{"developer"},
			want:  map[string]any{"userId": "user-id", "roles": []any{"developer"}},
		},
		{
			name:  "email and name",
			plan:  membershipResourceModel{UserID: types.StringUnknown(), Email: types.StringValue("A@example.com"), Name: types.StringValue("A")},
			roles: []string{"developer", "billing"},
			want:  map[string]any{"email": "A@example.com", "name": "A", "roles": []any{"developer", "billing"}},
		},
		{
			name:  "no roles",
			plan:  membershipResourceModel{UserID: types.StringValue("user-id")},
			roles: nil,
			want:  map[string]any{"userId": "user-id", "roles": []any{}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			created, _ := json.Marshal(map[string]any{"$id": "membership-id", "teamId": "org-id", "userId": "user-id", "roles": append([]string{}, tc.roles...), "confirm": true})
			client, requests := scriptedServer(t, map[string]scripted{
				"POST /v1/organization/memberships": {status: http.StatusCreated, body: string(created)},
			})

			if _, err := createMembership(client, tc.plan, tc.roles); err != nil {
				t.Fatal(err)
			}

			if len(*requests) != 1 {
				t.Fatalf("got %d requests, want 1", len(*requests))
			}
			if got := (*requests)[0].organization; got != "org-id" {
				t.Errorf("organization header = %q, want org-id", got)
			}
			var body map[string]any
			if err := json.Unmarshal([]byte((*requests)[0].body), &body); err != nil {
				t.Fatal(err)
			}
			if len(body) != len(tc.want) {
				t.Errorf("body %v, want exactly %v", body, tc.want)
			}
			for key, want := range tc.want {
				got, _ := json.Marshal(body[key])
				wantJSON, _ := json.Marshal(want)
				if string(got) != string(wantJSON) {
					t.Errorf("%s = %s, want %s", key, got, wantJSON)
				}
			}
		})
	}
}

// TestCreateMembershipSetsConfiguredRoles covers a create that lands on a
// pending invitation, such as one sent from the Console: the server confirms
// and returns it with the roles it was sent with, so the configured roles are
// set afterwards. When they already match, nothing more is sent.
func TestCreateMembershipSetsConfiguredRoles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		roles     []string
		wantPatch bool
	}{
		{name: "invitation roles differ", roles: []string{"billing"}, wantPatch: true},
		{name: "invitation roles match, repeats ignored", roles: []string{"developer", "developer"}, wantPatch: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client, requests := scriptedServer(t, map[string]scripted{
				"POST /v1/organization/memberships":                {status: http.StatusCreated, body: membershipJSON},
				"PATCH /v1/organization/memberships/membership-id": {body: `{"$id":"membership-id","teamId":"org-id","userId":"user-id","roles":["billing"],"confirm":true}`},
			})

			membership, err := createMembership(client, membershipResourceModel{UserID: types.StringValue("user-id")}, tc.roles)
			if err != nil {
				t.Fatal(err)
			}

			patched := len(*requests) == 2 && (*requests)[1].method == http.MethodPatch
			if patched != tc.wantPatch {
				t.Fatalf("requests %+v, want a roles update: %v", *requests, tc.wantPatch)
			}
			if !sameRoles(membership.Roles, tc.roles) {
				t.Errorf("roles = %v, want %v", membership.Roles, tc.roles)
			}
		})
	}
}

// TestCreateMembershipKeepsInvitationWhenRolesFail covers a roles update that
// fails after the server confirmed a pending invitation: the membership
// exists, so it comes back with the error for the caller to keep in state.
func TestCreateMembershipKeepsInvitationWhenRolesFail(t *testing.T) {
	t.Parallel()
	client, _ := scriptedServer(t, map[string]scripted{
		"POST /v1/organization/memberships":                {status: http.StatusCreated, body: membershipJSON},
		"PATCH /v1/organization/memberships/membership-id": {status: http.StatusUnauthorized, body: `{"message":"An organization owner must replace this legacy key before it can grant the owner role.","code":401,"type":"user_unauthorized"}`},
	})

	membership, err := createMembership(client, membershipResourceModel{UserID: types.StringValue("user-id")}, []string{"owner"})
	if err == nil {
		t.Fatal("expected the roles update error")
	}
	if membership == nil || membership.Id != "membership-id" || !sameRoles(membership.Roles, []string{"developer"}) {
		t.Errorf("membership = %+v, want the confirmed invitation with its own roles", membership)
	}
}

// TestAlreadyMemberHint checks the guidance added to the server's refusal of
// an account that is already a member: with a user ID it names the import ID
// of the existing membership, and other errors get none.
func TestAlreadyMemberHint(t *testing.T) {
	t.Parallel()

	// Produce the errors the way the SDK does, from real responses.
	c, _ := scriptedServer(t, map[string]scripted{
		"POST /v1/organization/memberships": {status: http.StatusConflict, body: `{"message":"Membership is already confirmed.","code":409,"type":"membership_already_confirmed"}`},
		"GET /v1/organization/memberships":  {status: http.StatusBadRequest, body: `{"message":"Invalid query","code":400,"type":"general_argument_invalid"}`},
	})
	_, conflict := c.CreateMembership([]string{})
	_, invalid := c.ListMemberships()
	var appErr *client.AppwriteError
	if !errors.As(conflict, &appErr) || !errors.As(invalid, &appErr) {
		t.Fatalf("got %T and %T, want *client.AppwriteError", conflict, invalid)
	}

	t.Run("finds the membership by user", func(t *testing.T) {
		t.Parallel()
		c, requests := scriptedServer(t, map[string]scripted{
			"GET /v1/organization/memberships": {body: `{"total":1,"memberships":[` + membershipJSON + `]}`},
		})
		hint := alreadyMemberHint(c, membershipResourceModel{UserID: types.StringValue("user-id")}, "org-id", conflict)
		if !strings.Contains(hint, "import it with the ID org-id/membership-id") {
			t.Errorf("hint %q does not name the import ID", hint)
		}
		if q := (*requests)[0].query; !strings.Contains(q, "userId") || !strings.Contains(q, "user-id") {
			t.Errorf("list query %q does not filter by the user", q)
		}
	})

	t.Run("by email names the format", func(t *testing.T) {
		t.Parallel()
		c, requests := scriptedServer(t, nil)
		hint := alreadyMemberHint(c, membershipResourceModel{UserID: types.StringUnknown(), Email: types.StringValue("a@example.com")}, "org-id", conflict)
		if !strings.Contains(hint, "organization_id/membership_id") {
			t.Errorf("hint %q does not give the import format", hint)
		}
		if len(*requests) != 0 {
			t.Errorf("made %d requests; there is no user ID to search by", len(*requests))
		}
	})

	t.Run("other errors get none", func(t *testing.T) {
		t.Parallel()
		c, _ := scriptedServer(t, nil)
		if hint := alreadyMemberHint(c, membershipResourceModel{UserID: types.StringValue("user-id")}, "org-id", invalid); hint != "" {
			t.Errorf("unrelated error got hint %q", hint)
		}
		if hint := alreadyMemberHint(c, membershipResourceModel{UserID: types.StringValue("user-id")}, "org-id", errors.New("network")); hint != "" {
			t.Errorf("non-API error got hint %q", hint)
		}
	})
}

func TestAdoptionMismatch(t *testing.T) {
	t.Parallel()
	membership := &models.Membership{Id: "membership-id", UserId: "user-id", UserEmail: "jane@example.com"}
	imported := membershipResourceModel{Email: types.StringNull()}

	if msg := adoptionMismatch(membershipResourceModel{Email: types.StringValue("Jane@Example.com")}, imported, membership); msg != "" {
		t.Errorf("the member's own address, in another case, was refused: %s", msg)
	}
	if msg := adoptionMismatch(membershipResourceModel{Email: types.StringValue("john@example.com")}, imported, membership); msg == "" {
		t.Error("another account's address was adopted")
	}
	// Only a first adoption is checked; a change after it replaces instead.
	adopted := membershipResourceModel{Email: types.StringValue("jane@example.com")}
	if msg := adoptionMismatch(membershipResourceModel{Email: types.StringValue("john@example.com")}, adopted, membership); msg != "" {
		t.Errorf("a change to an adopted address was checked: %s", msg)
	}
}

func TestSameRoles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b []string
		want bool
	}{
		{[]string{"developer", "billing"}, []string{"billing", "developer"}, true},
		{[]string{"developer", "developer"}, []string{"developer"}, true},
		{nil, []string{}, true},
		{[]string{"developer"}, []string{"owner"}, false},
		{[]string{"developer"}, []string{"developer", "owner"}, false},
	} {
		if got := sameRoles(tc.a, tc.b); got != tc.want {
			t.Errorf("sameRoles(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestRoleKeyPattern(t *testing.T) {
	t.Parallel()
	for role, want := range map[string]bool{
		"owner":                       true,
		"project-abc-developer":       true,
		"a" + strings.Repeat("b", 80): true,
		"a" + strings.Repeat("b", 81): false,
		"-owner":                      false,
		"":                            false,
		"has space":                   false,
	} {
		if got := roleKeyPattern.MatchString(role); got != want {
			t.Errorf("roleKeyPattern(%q) = %v, want %v", role, got, want)
		}
	}
}
