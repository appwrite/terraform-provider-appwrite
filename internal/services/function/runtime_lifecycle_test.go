package function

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
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// fakeFunction serves one function, "fn", on runtime and with active as its
// active deployment. Its runtime list has node-18.0 migrated to node-26. It
// records every request but the runtime list.
type fakeFunction struct {
	mu       sync.Mutex
	runtime  string
	active   string
	requests []string
	bodies   []map[string]any
}

func (f *fakeFunction) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/v1/functions/runtimes" {
		_, _ = w.Write([]byte(`{"runtimes":[{"$id":"node-18.0","stage":"migrated","replacement":"node-26"},{"$id":"node-26","stage":"supported"}]}`))
		return
	}
	body := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&body)
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.bodies = append(f.bodies, body)
	if runtime, ok := body["runtime"].(string); ok {
		f.runtime = runtime
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"$id": "fn", "name": "f", "runtime": f.runtime, "enabled": true, "logging": true, "timeout": 15, "deploymentId": f.active,
	})
}

func newFakeFunction(t *testing.T, runtime, active string) (*fakeFunction, *common.AppwriteClients) {
	t.Helper()
	f := &fakeFunction{runtime: runtime, active: active}
	server := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(server.Close)
	return f, &common.AppwriteClients{BaseOptions: []client.ClientOption{appwrite.WithEndpoint(server.URL + "/v1")}, ProjectID: "p"}
}

func functionModel(runtime, stage, replacement string) functionResourceModel {
	optional := func(v string) types.String {
		if v == "" {
			return types.StringNull()
		}
		return types.StringValue(v)
	}
	list := types.ListNull(types.StringType)
	return functionResourceModel{
		ID: types.StringValue("fn"), Name: types.StringValue("f"), Runtime: types.StringValue(runtime),
		Enabled: types.BoolValue(true), Logging: types.BoolValue(true), Timeout: types.Int64Value(15),
		Execute: list, Events: list, Scopes: list, ProjectID: types.StringValue("p"),
		Stage: optional(stage), Replacement: optional(replacement),
	}
}

// TestUpdateSendsRuntimeOnlyWhenChanged: once Appwrite has migrated a
// function, the state keeps the configured runtime, and resending it would
// switch the function back (or be refused) on every apply.
func TestUpdateSendsRuntimeOnlyWhenChanged(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var s resource.SchemaResponse
	NewFunctionResource().Schema(ctx, resource.SchemaRequest{}, &s)

	for name, tc := range map[string]struct {
		server              string
		state, plan         functionResourceModel
		wantSent            any
		wantRuntime, wantSt string
	}{
		"unchanged": {
			server: "node-26", state: functionModel("node-26", "supported", ""), plan: functionModel("node-26", "supported", ""),
			wantRuntime: "node-26", wantSt: "supported",
		},
		"migrated": {
			server: "node-26", state: functionModel("node-18.0", "migrated", "node-26"), plan: functionModel("node-18.0", "migrated", "node-26"),
			wantRuntime: "node-18.0", wantSt: "migrated",
		},
		"changed": {
			server: "node-26", state: functionModel("node-18.0", "migrated", "node-26"), plan: functionModel("node-26", "supported", ""),
			wantSent: "node-26", wantRuntime: "node-26", wantSt: "supported",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake, clients := newFakeFunction(t, tc.server, "")
			tc.plan.Name = types.StringValue("renamed")
			plan, state := tfsdk.Plan{Schema: s.Schema}, tfsdk.State{Schema: s.Schema}
			if d := plan.Set(ctx, &tc.plan); d.HasError() {
				t.Fatal(d)
			}
			if d := state.Set(ctx, &tc.state); d.HasError() {
				t.Fatal(d)
			}
			resp := &resource.UpdateResponse{State: tfsdk.State{Schema: s.Schema, Raw: plan.Raw.Copy()}}
			(&functionResource{clients: clients}).Update(ctx, resource.UpdateRequest{Plan: plan, State: state}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}

			if sent := fake.bodies[0]["runtime"]; sent != tc.wantSent {
				t.Errorf("sent runtime %v, want %v", sent, tc.wantSent)
			}
			var got functionResourceModel
			resp.State.Get(ctx, &got)
			if got.Runtime.ValueString() != tc.wantRuntime || got.Stage.ValueString() != tc.wantSt {
				t.Errorf("state runtime %s stage %s, want %s %s", got.Runtime, got.Stage, tc.wantRuntime, tc.wantSt)
			}
		})
	}
}

// TestDeleteKeepsActiveDeployment: by default Terraform destroys a replaced
// deployment before creating the new one. Deleting the active one first
// leaves the function with nothing to serve when Appwrite then refuses the
// new deployment, as it does once the runtime is frozen.
func TestDeleteKeepsActiveDeployment(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var s resource.SchemaResponse
	NewDeploymentResource().Schema(ctx, resource.SchemaRequest{}, &s)

	for name, tc := range map[string]struct {
		active  string
		deleted bool
	}{
		"active":   {active: "dep"},
		"inactive": {active: "other", deleted: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake, clients := newFakeFunction(t, "node-26", tc.active)
			model := deploymentResourceModel{
				ID: types.StringValue("dep"), FunctionID: types.StringValue("fn"), ProjectID: types.StringValue("p"),
				Timeouts: timeouts.Value{Object: types.ObjectNull(map[string]attr.Type{"create": types.StringType})},
			}
			state := tfsdk.State{Schema: s.Schema}
			if d := state.Set(ctx, &model); d.HasError() {
				t.Fatal(d)
			}
			resp := &resource.DeleteResponse{}
			(&deploymentResource{clients: clients}).Delete(ctx, resource.DeleteRequest{State: state}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}

			deleted := strings.Contains(strings.Join(fake.requests, ","), "DELETE /v1/functions/fn/deployments/dep")
			if deleted != tc.deleted {
				t.Errorf("deleted = %v, want %v (requests %v)", deleted, tc.deleted, fake.requests)
			}
			if warned := resp.Diagnostics.WarningsCount() > 0; warned == tc.deleted {
				t.Errorf("warned = %v for deleted = %v", warned, tc.deleted)
			}
		})
	}
}
