package common

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	sdkclient "github.com/appwrite/sdk-for-go/v7/client"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	RuntimeStageSupported  = "supported"
	RuntimeStageDeprecated = "deprecated"
	RuntimeStageFrozen     = "frozen"
	RuntimeStageMigrated   = "migrated"
	RuntimeStageRemoved    = "removed"
)

var runtimeStageOrder = []string{RuntimeStageSupported, RuntimeStageDeprecated, RuntimeStageFrozen, RuntimeStageMigrated, RuntimeStageRemoved}

const (
	RuntimeStageDescription       = "Where the runtime is in Appwrite's runtime lifecycle: supported, deprecated, frozen, migrated or removed. Null when the server does not report stages."
	RuntimeReplacementDescription = "The runtime Appwrite moves this resource to when its runtime is migrated. Null when none is scheduled."
)

// RuntimeStage is one entry of GET /v1/{functions,sites}/runtimes. Servers
// older than the runtime lifecycle report no stage.
type RuntimeStage struct {
	ID           string `json:"$id"`
	Stage        string `json:"stage"`
	DeprecatedAt string `json:"deprecatedAt"`
	FrozenAt     string `json:"frozenAt"`
	MigratedAt   string `json:"migratedAt"`
	RemovedAt    string `json:"removedAt"`
	Replacement  string `json:"replacement"`
}

// Reached reports whether the runtime is in stage or a later one.
func (s RuntimeStage) Reached(stage string) bool {
	current := slices.Index(runtimeStageOrder, s.Stage)
	return current >= 0 && current >= slices.Index(runtimeStageOrder, stage)
}

type RuntimeStages map[string]RuntimeStage

// Values returns the stage and replacement to record for runtime.
func (s RuntimeStages) Values(runtime string) (stage, replacement types.String) {
	entry, ok := s[runtime]
	if !ok || entry.Stage == "" {
		return types.StringNull(), types.StringNull()
	}
	replacement = types.StringNull()
	if entry.Replacement != "" {
		replacement = types.StringValue(entry.Replacement)
	}
	return types.StringValue(entry.Stage), replacement
}

type runtimeStagesEntry struct {
	mu     sync.Mutex
	stages RuntimeStages
}

var runtimeStagesCache sync.Map

// RuntimeStages lists the runtimes of kind ("functions" or "sites") once per
// provider run: every function and site in a plan reads the same list. A
// failed listing is not kept, so the next caller retries it.
func (ac *AppwriteClients) RuntimeStages(projectID, kind string) (RuntimeStages, error) {
	value, _ := runtimeStagesCache.LoadOrStore(fmt.Sprintf("%p/%s/%s", ac, projectID, kind), &runtimeStagesEntry{})
	entry, ok := value.(*runtimeStagesEntry)
	if !ok {
		return nil, fmt.Errorf("runtime stages cache holds %T", value)
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.stages == nil {
		stages, err := ac.listRuntimeStages(projectID, kind)
		if err != nil {
			return nil, err
		}
		entry.stages = stages
	}
	return entry.stages, nil
}

func (ac *AppwriteClients) listRuntimeStages(projectID, kind string) (RuntimeStages, error) {
	client := ac.ClientForProject(projectID)
	resp, err := client.Call("GET", "/"+kind+"/runtimes", map[string]interface{}{
		"X-Appwrite-Project": projectID,
		"accept":             "application/json",
	}, map[string]interface{}{"total": false})
	if err != nil {
		return nil, err
	}
	body, err := sdkclient.ResponseBody(resp)
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Runtimes []RuntimeStage `json:"runtimes"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, err
	}
	stages := make(RuntimeStages, len(decoded.Runtimes))
	for _, runtime := range decoded.Runtimes {
		stages[runtime.ID] = runtime
	}
	return stages, nil
}

// RecordedRuntime is the runtime a function or site keeps in state. Once its
// runtime is migrated, Appwrite reports the replacement; recording that would
// plan a switch back to the configured runtime, which Appwrite refuses (or,
// before it enforces stages, performs). So while the server runs exactly the
// replacement of the runtime held before, that runtime stays. stages may be
// nil, when the server did not list them; replacement is then the one held
// in state.
func RecordedRuntime(prior, priorReplacement types.String, actual string, stages RuntimeStages) string {
	held := prior.ValueString()
	if held == "" || held == actual {
		return actual
	}
	replacement := priorReplacement.ValueString()
	if entry, ok := stages[held]; ok {
		if !entry.Reached(RuntimeStageMigrated) {
			return actual
		}
		replacement = entry.Replacement
	}
	if replacement != "" && replacement == actual {
		return held
	}
	return actual
}

// RuntimeStageWarning describes a runtime in the deprecated stage or later,
// naming its dates and replacement. ok is false for a supported runtime.
func RuntimeStageWarning(attribute, runtime string, entry RuntimeStage) (summary, detail string, ok bool) {
	if !entry.Reached(RuntimeStageDeprecated) {
		return "", "", false
	}
	summary = fmt.Sprintf("Runtime %s is %s", runtime, entry.Stage)

	var sentences []string
	if date := day(entry.DeprecatedAt); date != "" {
		sentences = append(sentences, fmt.Sprintf("Appwrite deprecated %s on %s.", runtime, date))
	}
	if date := day(entry.FrozenAt); date != "" {
		sentences = append(sentences, fmt.Sprintf("%s it accepts no new deployments.", since(entry, RuntimeStageFrozen, date)))
	}
	if date := day(entry.MigratedAt); date != "" {
		target := "a supported runtime"
		if entry.Replacement != "" {
			target = entry.Replacement
		}
		if entry.Reached(RuntimeStageMigrated) {
			sentences = append(sentences, fmt.Sprintf("On %s Appwrite moved functions and sites on it to %s.", date, target))
		} else {
			sentences = append(sentences, fmt.Sprintf("On %s Appwrite moves functions and sites still on it to %s.", date, target))
		}
	}
	if date := day(entry.RemovedAt); date != "" {
		sentences = append(sentences, fmt.Sprintf("%s it can no longer run.", since(entry, RuntimeStageRemoved, date)))
	}
	if entry.Replacement != "" {
		sentences = append(sentences, fmt.Sprintf("Set %s = %q.", attribute, entry.Replacement))
	} else {
		sentences = append(sentences, fmt.Sprintf("Set %s to a supported runtime.", attribute))
	}
	return summary, strings.Join(sentences, " "), true
}

func since(entry RuntimeStage, stage, date string) string {
	if entry.Reached(stage) {
		return "Since " + date
	}
	return "From " + date
}

func day(timestamp string) string {
	if len(timestamp) < len("2006-01-02") {
		return timestamp
	}
	return timestamp[:len("2006-01-02")]
}

// RuntimeState is the runtime a function or site keeps in state, with its stage
// and replacement.
type RuntimeState struct {
	Runtime, Stage, Replacement types.String
}

// RecordRuntime returns the RuntimeState to keep once Appwrite reports actual,
// given the one held before: the plan on create and update, which keeps a
// stage and replacement known at plan time so the apply matches the plan, and
// the prior state on read. Without a runtime list, an unchanged runtime keeps
// the stage it had.
func (ac *AppwriteClients) RecordRuntime(projectID, kind string, prior RuntimeState, actual string, planned bool) RuntimeState {
	stages, err := ac.RuntimeStages(projectID, kind)
	recorded := RuntimeState{Runtime: types.StringValue(RecordedRuntime(prior.Runtime, prior.Replacement, actual, stages))}
	known := !prior.Stage.IsUnknown() && !prior.Replacement.IsUnknown() && recorded.Runtime.Equal(prior.Runtime)
	switch {
	case planned && known, err != nil && known:
		recorded.Stage, recorded.Replacement = prior.Stage, prior.Replacement
	case err == nil:
		recorded.Stage, recorded.Replacement = stages.Values(recorded.Runtime.ValueString())
	default:
		recorded.Stage, recorded.Replacement = types.StringNull(), types.StringNull()
	}
	return recorded
}

// PlanRuntimeStage plans the stage and replacement of the configured runtime
// and warns on the runtime attribute when it is deprecated or later. Without
// a runtime list it leaves them as the framework planned them, unless the
// runtime is unchanged, in which case they keep their prior values.
func PlanRuntimeStage(ctx context.Context, clients *AppwriteClients, kind string, attribute path.Path, projectID, runtime types.String, prior RuntimeState, plan *tfsdk.Plan) diag.Diagnostics {
	var diags diag.Diagnostics
	if clients == nil || runtime.IsUnknown() || runtime.IsNull() {
		return diags
	}
	stage, replacement := types.StringUnknown(), types.StringUnknown()
	project, err := ResolveProjectID(clients, projectID)
	var stages RuntimeStages
	if err == nil {
		stages, err = clients.RuntimeStages(project, kind)
	}
	switch {
	case err == nil:
		stage, replacement = stages.Values(runtime.ValueString())
	case runtime.Equal(prior.Runtime):
		stage, replacement = prior.Stage, prior.Replacement
	}
	diags.Append(plan.SetAttribute(ctx, path.Root("stage"), stage)...)
	diags.Append(plan.SetAttribute(ctx, path.Root("replacement"), replacement)...)

	if entry, ok := stages[runtime.ValueString()]; ok {
		if summary, detail, ok := RuntimeStageWarning(attribute.String(), runtime.ValueString(), entry); ok {
			diags.AddAttributeWarning(attribute, summary, detail)
		}
	}
	return diags
}
