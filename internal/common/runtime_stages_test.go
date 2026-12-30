package common_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/client"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const runtimesBody = `{"total":0,"runtimes":[
{"$id":"node-18.0","stage":"migrated","deprecatedAt":"2026-12-22T00:00:00.000+00:00","frozenAt":"2027-02-28T00:00:00.000+00:00","migratedAt":"2027-04-30T00:00:00.000+00:00","removedAt":null,"replacement":"node-26"},
{"$id":"node-22","stage":"deprecated","deprecatedAt":"2027-04-30T00:00:00.000+00:00","frozenAt":"2027-06-30T00:00:00.000+00:00","migratedAt":"2027-08-31T00:00:00.000+00:00","removedAt":null,"replacement":"node-26"},
{"$id":"node-26","stage":"supported","deprecatedAt":"2029-04-30T00:00:00.000+00:00","frozenAt":null,"migratedAt":null,"removedAt":null,"replacement":null},
{"$id":"node-16.0"}]}`

func runtimesServer(t *testing.T, status int, body string) (*common.AppwriteClients, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/functions/runtimes" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return &common.AppwriteClients{BaseOptions: []client.ClientOption{appwrite.WithEndpoint(server.URL + "/v1")}}, &calls
}

func TestRuntimeStagesListedOnce(t *testing.T) {
	t.Parallel()
	clients, calls := runtimesServer(t, http.StatusOK, runtimesBody)

	for range 3 {
		stages, err := clients.RuntimeStages("p", "functions")
		if err != nil {
			t.Fatal(err)
		}
		if got := stages["node-22"]; got.Stage != "deprecated" || got.Replacement != "node-26" || got.FrozenAt != "2027-06-30T00:00:00.000+00:00" {
			t.Fatalf("node-22 = %+v", got)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("listed runtimes %d times, want once", calls.Load())
	}
}

func TestRuntimeStagesRetriedAfterFailure(t *testing.T) {
	t.Parallel()
	clients, calls := runtimesServer(t, http.StatusServiceUnavailable, `{"message":"unavailable"}`)

	for range 2 {
		if _, err := clients.RuntimeStages("p", "functions"); err == nil {
			t.Fatal("expected an error")
		}
	}
	if calls.Load() != 2 {
		t.Errorf("listed runtimes %d times, want a retry after the failure", calls.Load())
	}
}

func TestRuntimeStagesValues(t *testing.T) {
	t.Parallel()
	clients, _ := runtimesServer(t, http.StatusOK, runtimesBody)
	stages, err := clients.RuntimeStages("p", "functions")
	if err != nil {
		t.Fatal(err)
	}

	for runtime, want := range map[string][2]types.String{
		"node-22":   {types.StringValue("deprecated"), types.StringValue("node-26")},
		"node-26":   {types.StringValue("supported"), types.StringNull()},
		"node-16.0": {types.StringNull(), types.StringNull()},
		"php-8.0":   {types.StringNull(), types.StringNull()},
	} {
		stage, replacement := stages.Values(runtime)
		if !stage.Equal(want[0]) || !replacement.Equal(want[1]) {
			t.Errorf("%s: stage %s, replacement %s; want %s, %s", runtime, stage, replacement, want[0], want[1])
		}
	}
}

func TestRecordedRuntime(t *testing.T) {
	t.Parallel()
	clients, _ := runtimesServer(t, http.StatusOK, runtimesBody)
	stages, err := clients.RuntimeStages("p", "functions")
	if err != nil {
		t.Fatal(err)
	}
	s, null := types.StringValue, types.StringNull()

	for _, tc := range []struct {
		name                    string
		prior, priorReplacement types.String
		actual                  string
		stages                  common.RuntimeStages
		want                    string
	}{
		{name: "unchanged", prior: s("node-22"), priorReplacement: s("node-26"), actual: "node-22", stages: stages, want: "node-22"},
		{name: "import", prior: null, priorReplacement: null, actual: "node-22", stages: stages, want: "node-22"},
		{name: "migrated to its replacement", prior: s("node-18.0"), priorReplacement: null, actual: "node-26", stages: stages, want: "node-18.0"},
		{name: "migrated elsewhere", prior: s("node-18.0"), priorReplacement: s("node-26"), actual: "node-24", stages: stages, want: "node-24"},
		{name: "switched before migration", prior: s("node-22"), priorReplacement: s("node-26"), actual: "node-26", stages: stages, want: "node-26"},
		{name: "not listed, moved to the replacement held", prior: s("node-14.5"), priorReplacement: s("node-26"), actual: "node-26", stages: stages, want: "node-14.5"},
		{name: "no list, moved to the replacement held", prior: s("node-18.0"), priorReplacement: s("node-26"), actual: "node-26", stages: nil, want: "node-18.0"},
		{name: "no list, no replacement held", prior: s("node-18.0"), priorReplacement: null, actual: "node-26", stages: nil, want: "node-26"},
	} {
		if got := common.RecordedRuntime(tc.prior, tc.priorReplacement, tc.actual, tc.stages); got != tc.want {
			t.Errorf("%s: recorded %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestRecordRuntimeWithoutList(t *testing.T) {
	t.Parallel()
	clients, _ := runtimesServer(t, http.StatusNotFound, `{"message":"not found","code":404,"type":"general_route_not_found"}`)
	s := types.StringValue
	prior := common.RuntimeState{Runtime: s("node-22"), Stage: s("deprecated"), Replacement: s("node-26")}

	if got := clients.RecordRuntime("p", "functions", prior, "node-22", false); !got.Stage.Equal(s("deprecated")) || !got.Replacement.Equal(s("node-26")) {
		t.Errorf("unchanged runtime lost its stage: %+v", got)
	}
	if got := clients.RecordRuntime("p", "functions", prior, "node-24", false); !got.Runtime.Equal(s("node-24")) || !got.Stage.IsNull() || !got.Replacement.IsNull() {
		t.Errorf("changed runtime kept the old stage: %+v", got)
	}
}

func TestRuntimeStageWarning(t *testing.T) {
	t.Parallel()
	clients, _ := runtimesServer(t, http.StatusOK, runtimesBody)
	stages, err := clients.RuntimeStages("p", "functions")
	if err != nil {
		t.Fatal(err)
	}

	if _, _, ok := common.RuntimeStageWarning("runtime", "node-26", stages["node-26"]); ok {
		t.Error("warned about a supported runtime")
	}
	if _, _, ok := common.RuntimeStageWarning("runtime", "node-16.0", stages["node-16.0"]); ok {
		t.Error("warned about a runtime without a stage")
	}

	summary, detail, ok := common.RuntimeStageWarning("runtime", "node-22", stages["node-22"])
	if !ok || summary != "Runtime node-22 is deprecated" {
		t.Fatalf("summary %q", summary)
	}
	for _, want := range []string{"deprecated node-22 on 2027-04-30", "From 2027-06-30 it accepts no new deployments", "On 2027-08-31 Appwrite moves", `Set runtime = "node-26".`} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail %q lacks %q", detail, want)
		}
	}

	_, detail, _ = common.RuntimeStageWarning("build_runtime", "node-18.0", stages["node-18.0"])
	for _, want := range []string{"Since 2027-02-28 it accepts no new deployments", "On 2027-04-30 Appwrite moved", `Set build_runtime = "node-26".`} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail %q lacks %q", detail, want)
		}
	}
}
