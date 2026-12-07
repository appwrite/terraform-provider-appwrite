package project

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func environmentPlan(t *testing.T, environmentID, name string, resources ...string) environmentResourceModel {
	t.Helper()
	m := environmentResourceModel{
		ID:        types.StringValue(environmentID),
		ProjectID: types.StringUnknown(),
		Name:      types.StringValue(name),
		Resources: types.SetNull(types.StringType),
		CreatedAt: types.StringUnknown(),
		UpdatedAt: types.StringUnknown(),
	}
	if resources != nil {
		set, diags := types.SetValueFrom(context.Background(), types.StringType, resources)
		if diags.HasError() {
			t.Fatalf("resources: %v", diags)
		}
		m.Resources = set
	}
	return m
}

func TestEnvironmentRoutes(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	state, errText := c.create(environmentPlan(t, "staging", "Staging", "user", "database", "table"))
	if errText != "" {
		t.Fatalf("create: %s", errText)
	}
	refreshed, _ := c.read(state)
	sameState(t, "refresh", refreshed, state)

	var created environmentResourceModel
	state.Get(context.Background(), &created)
	if created.ProjectID.ValueString() != fakeProjectID || created.CreatedAt.ValueString() == "" {
		t.Errorf("project_id %s, created_at %s after create", created.ProjectID, created.CreatedAt)
	}

	// Appwrite does not report what an environment was copied with, so an
	// import reads everything else.
	for _, importID := range []string{"staging", fakeProjectID + "/staging"} {
		var imported environmentResourceModel
		c.imported(importID).Get(context.Background(), &imported)
		imported.Resources = created.Resources
		sameState(t, "import of "+importID, c.state(imported), state)
	}

	renamed := created
	renamed.Name = types.StringValue("Staging 2")
	renamed.UpdatedAt = types.StringUnknown()
	state, errText = c.update(created, renamed)
	if errText != "" {
		t.Fatalf("update: %s", errText)
	}
	c.delete(state)

	checkWrites(t, fake.writes(), []authRequest{
		{http.MethodPost, "/v1/project/environments", map[string]any{
			"environmentId": "staging", "name": "Staging", "resources": []any{"database", "table", "user"},
		}},
		{http.MethodPatch, "/v1/project/environments/staging", map[string]any{"name": "Staging 2"}},
		{http.MethodDelete, "/v1/project/environments/staging", map[string]any{}},
	})
	if _, exists := c.read(state); exists {
		t.Error("read after delete kept the resource")
	}
}

// Without resources, nothing is sent for them, and the environment starts
// empty.
func TestEnvironmentWithoutResources(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	if _, errText := c.create(environmentPlan(t, "empty", "Empty")); errText != "" {
		t.Fatalf("create: %s", errText)
	}
	checkWrites(t, fake.writes(), []authRequest{
		{http.MethodPost, "/v1/project/environments", map[string]any{"environmentId": "empty", "name": "Empty"}},
	})
}

// When the copy cannot be queued, Appwrite has created the environment and
// fails the request anyway. Create saves it, so Terraform taints it and
// replaces it on the next apply rather than failing on its ID.
func TestEnvironmentCopyNotQueued(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	fake.failCopy = true
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	state, errText := c.create(environmentPlan(t, "staging", "Staging", "user"))
	if errText == "" {
		t.Fatal("create succeeded, want the server's error")
	}
	var saved environmentResourceModel
	state.Get(context.Background(), &saved)
	if saved.ID.ValueString() != "staging" {
		t.Errorf("state after the failed create has id %s, want the environment saved", saved.ID)
	}
}

// A server error does not prove the request created the environment. When
// the ID already belonged to one, adopting it would have the next apply
// delete someone else's environment, so nothing is saved.
func TestEnvironmentServerErrorKeepsExisting(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	if _, errText := c.create(environmentPlan(t, "staging", "Staging")); errText != "" {
		t.Fatalf("create: %s", errText)
	}
	fake.failCreate = true
	state, errText := c.create(environmentPlan(t, "staging", "Staging", "user"))
	if errText == "" {
		t.Fatal("create succeeded, want the server's error")
	}
	if !state.Raw.IsNull() {
		t.Error("the failed create saved the environment that was already there to state")
	}
}

// Without resources nothing is copied, so a server error cannot be the copy
// failing to queue, and nothing is saved.
func TestEnvironmentServerErrorWithoutCopy(t *testing.T) {
	t.Parallel()
	fake, server := newFakeProjectServer(t)
	fake.failCreate = true
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	state, errText := c.create(environmentPlan(t, "staging", "Staging"))
	if errText == "" {
		t.Fatal("create succeeded, want the server's error")
	}
	if !state.Raw.IsNull() {
		t.Error("the failed create saved an environment to state")
	}
}

func TestEnvironmentAlreadyExists(t *testing.T) {
	t.Parallel()
	_, server := newFakeProjectServer(t)
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))

	if _, errText := c.create(environmentPlan(t, "staging", "Staging")); errText != "" {
		t.Fatalf("create: %s", errText)
	}
	state, errText := c.create(environmentPlan(t, "staging", "Staging"))
	if !strings.Contains(errText, "terraform import") {
		t.Errorf("duplicate create: %q, want guidance to import", errText)
	}
	// The environment that exists is not this resource's, so nothing is
	// saved to be destroyed later.
	if !state.Raw.IsNull() {
		t.Error("the duplicate create saved the other environment to state")
	}
}

func TestEnvironmentResourcesRequireReplace(t *testing.T) {
	t.Parallel()
	set := func(values ...string) types.Set {
		s, _ := types.SetValueFrom(context.Background(), types.StringType, values)
		return s
	}
	for _, tc := range []struct {
		name         string
		state, plan  types.Set
		wantReplaced bool
	}{
		{"unchanged", set("user"), set("user"), false},
		{"changed", set("user"), set("user", "team"), true},
		{"removed", set("user"), types.SetNull(types.StringType), true},
		{"set on an import", types.SetNull(types.StringType), set("user"), false},
	} {
		resp := &setplanmodifier.RequiresReplaceIfFuncResponse{}
		resourcesRequireReplace(context.Background(), planmodifier.SetRequest{StateValue: tc.state, PlanValue: tc.plan}, resp)
		if resp.RequiresReplace != tc.wantReplaced {
			t.Errorf("%s: replace %t, want %t", tc.name, resp.RequiresReplace, tc.wantReplaced)
		}
	}
}

func TestEnvironmentImportIDs(t *testing.T) {
	t.Parallel()
	_, server := newFakeProjectServer(t)
	c := newCRUD(t, NewEnvironmentResource(), testClients(server.URL))
	for _, importID := range []string{"", "a/", "/b", "a/b/c"} {
		if !c.importRefused(importID) {
			t.Errorf("import of %q was accepted", importID)
		}
	}
}
