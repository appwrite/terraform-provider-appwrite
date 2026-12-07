package waf

import (
	"encoding/json"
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
