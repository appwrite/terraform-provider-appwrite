package waf

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The data source fills the resource's model with the resource's
// mapRuleToState and copies it into its own model. An attribute added to the resource but not to the data
// source schema fails only at read time against a real server, so check here
// that the model fits.
func TestDataSourceModelFitsSchema(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewRuleDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	limit, interval := int64(100), int64(60)
	rule := &apiRule{
		ID: "limit", Action: typeRateLimit, Name: "Limit", ResourceType: resourceTypeAPI, Enabled: true,
		Conditions: []json.RawMessage{json.RawMessage(`{"method":"equal","attribute":"ip","values":["192.0.2.10"]}`)},
		Limit:      &limit, Interval: &interval,
	}
	model := ruleResourceModel{
		ID:          types.StringValue("limit"),
		Description: types.StringNull(),
		ResourceID:  types.StringNull(),
		Conditions:  types.ListNull(types.StringType),
		ProjectID:   types.StringValue("project"),
	}
	if diags := mapRuleToState(ctx, rule, &model); diags.HasError() {
		t.Fatalf("mapping: %v", diags)
	}
	state := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	dsModel := dataSourceModelFrom(model)
	if diags := state.Set(ctx, &dsModel); diags.HasError() {
		t.Errorf("the model does not fit the schema: %v", diags)
	}
}

// A password challenge reports its attempt limits through the data source,
// and never its password: Appwrite keeps only a hash, and a data source has no
// configuration to carry one over from.
func TestDataSourcePasswordChallenge(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewRuleDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	for _, name := range []string{"password", "password_wo", "password_wo_version"} {
		if _, ok := schemaResp.Schema.Attributes[name]; ok {
			t.Errorf("the data source schema has %s", name)
		}
	}

	challengeType, ttl := challengeTypePassword, int64(3600)
	attempts, attemptsInterval := int64(5), int64(120)
	rule := &apiRule{
		ID: "gate", Action: typeChallenge, Name: "Gate", ResourceType: "sites", Enabled: true,
		ChallengeType: &challengeType, TTL: &ttl,
		Attempts: &attempts, AttemptsInterval: &attemptsInterval,
	}
	// The resource's model can hold a configured password; the copy must
	// drop it.
	model := ruleResourceModel{
		ID:          types.StringValue("gate"),
		Description: types.StringNull(),
		ResourceID:  types.StringValue("site"),
		Conditions:  types.ListNull(types.StringType),
		ProjectID:   types.StringValue("project"),
		Password:    types.StringValue("hunter2"),
	}
	if diags := mapRuleToState(ctx, rule, &model); diags.HasError() {
		t.Fatalf("mapping: %v", diags)
	}
	dsModel := dataSourceModelFrom(model)
	state := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := state.Set(ctx, &dsModel); diags.HasError() {
		t.Fatalf("the model does not fit the schema: %v", diags)
	}

	var got ruleDataSourceModel
	if diags := state.Get(ctx, &got); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	if got.ChallengeType.ValueString() != challengeTypePassword {
		t.Errorf("challenge_type = %s, want %s", got.ChallengeType, challengeTypePassword)
	}
	if got.Attempts.ValueInt64() != attempts || got.AttemptsInterval.ValueInt64() != attemptsInterval {
		t.Errorf("attempts = %s, attempts_interval = %s, want %d and %d",
			got.Attempts, got.AttemptsInterval, attempts, attemptsInterval)
	}
	if !got.Difficulty.IsNull() {
		t.Errorf("difficulty = %s, want null on a password challenge", got.Difficulty)
	}
	if raw := state.Raw.String(); strings.Contains(raw, "hunter2") {
		t.Error("the password reached the data source's state")
	}
}
