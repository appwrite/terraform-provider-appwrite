package project

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func labelsPlan(t *testing.T, labels ...string) labelsResourceModel {
	t.Helper()
	set, diags := types.SetValueFrom(context.Background(), types.StringType, labels)
	if diags.HasError() {
		t.Fatalf("labels: %v", diags)
	}
	return labelsResourceModel{ID: types.StringUnknown(), ProjectID: types.StringUnknown(), Labels: set}
}

func TestLabelsRoutes(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewLabelsResource(), testClients(server.URL))

	state, errText := c.create(labelsPlan(t, "production", "eu"))
	if errText != "" {
		t.Fatalf("create: %s", errText)
	}
	refreshed, _ := c.read(state)
	sameState(t, "refresh", refreshed, state)
	sameState(t, "import", c.imported(fakeProjectID), state)

	var created labelsResourceModel
	state.Get(context.Background(), &created)
	if created.ID.ValueString() != fakeProjectID || created.ProjectID.ValueString() != fakeProjectID {
		t.Errorf("id %s, project_id %s, want both %s", created.ID, created.ProjectID, fakeProjectID)
	}

	state, errText = c.update(created, labelsPlan(t, "staging"))
	if errText != "" {
		t.Fatalf("update: %s", errText)
	}
	c.delete(state)

	// Sorted, so the request does not depend on the set's order; destroy
	// leaves the project with no labels, as a new one has.
	checkWrites(t, fake.writes(), []authRequest{
		{http.MethodPut, "/v1/project/labels", map[string]any{"labels": []any{"eu", "production"}}},
		{http.MethodPut, "/v1/project/labels", map[string]any{"labels": []any{"staging"}}},
		{http.MethodPut, "/v1/project/labels", map[string]any{"labels": []any{}}},
	})
	if len(fake.labels) != 0 {
		t.Errorf("labels %v after destroy, want none", fake.labels)
	}
}

func prefsPlan(prefs string) prefsResourceModel {
	return prefsResourceModel{ID: types.StringUnknown(), ProjectID: types.StringUnknown(), Prefs: types.StringValue(prefs)}
}

func TestPrefsRoutes(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewPrefsResource(), testClients(server.URL))

	// The configuration's spelling is kept: the server returns the keys in
	// another order and 2.0 as 2.
	configured := `{"theme":"dark","limits":{"max":2.0}}`
	state, errText := c.create(prefsPlan(configured))
	if errText != "" {
		t.Fatalf("create: %s", errText)
	}
	var created prefsResourceModel
	state.Get(context.Background(), &created)
	if created.Prefs.ValueString() != configured {
		t.Errorf("prefs %s after create, want the configured %s", created.Prefs, configured)
	}
	refreshed, _ := c.read(state)
	sameState(t, "refresh", refreshed, state)

	// An import has no spelling to keep, so it reads the canonical form.
	var imported prefsResourceModel
	c.imported(fakeProjectID).Get(context.Background(), &imported)
	if want := `{"limits":{"max":2},"theme":"dark"}`; imported.Prefs.ValueString() != want {
		t.Errorf("imported prefs %s, want %s", imported.Prefs, want)
	}

	// An empty object is sent as an empty array, which the route accepts.
	state, errText = c.update(created, prefsPlan(`{}`))
	if errText != "" {
		t.Fatalf("update to {}: %s", errText)
	}
	var emptied prefsResourceModel
	state.Get(context.Background(), &emptied)
	if emptied.Prefs.ValueString() != "{}" {
		t.Errorf("prefs %s after emptying, want {}", emptied.Prefs)
	}

	fake.resetRequests()
	state, errText = c.update(emptied, prefsPlan(`{"a":1}`))
	if errText != "" {
		t.Fatalf("update: %s", errText)
	}
	c.delete(state)
	checkWrites(t, fake.writes(), []authRequest{
		{http.MethodPut, "/v1/project/prefs", map[string]any{"prefs": map[string]any{"a": 1.0}}},
		{http.MethodPut, "/v1/project/prefs", map[string]any{"prefs": []any{}}},
	})
	if len(fake.prefs) != 0 {
		t.Errorf("prefs %v after destroy, want none", fake.prefs)
	}
}

func TestProjectPrefsBodyKeepsLargeIntegers(t *testing.T) {
	t.Parallel()
	body, err := projectPrefsBody(`{"id":9007199254740993}`)
	if err != nil {
		t.Fatal(err)
	}
	prefs, _ := body.(map[string]any)
	number, ok := prefs["id"].(json.Number)
	if !ok || number.String() != "9007199254740993" {
		t.Errorf("body %#v, want the integer's exact digits", body)
	}
}

func TestImportIDsOfLabelsAndPrefs(t *testing.T) {
	t.Parallel()
	_, server := newFakeProjectServer(t)
	clients := testClients(server.URL)
	for _, c := range []*crud{newCRUD(t, NewLabelsResource(), clients), newCRUD(t, NewPrefsResource(), clients)} {
		for _, id := range []string{"", "a/b"} {
			if !c.importRefused(id) {
				t.Errorf("%T: import of %q was accepted", c.resource, id)
			}
		}
	}
}
