package proxy

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The data source fills the resource's model with the resource's
// mapRuleToState. An attribute added to the resource but not to the data
// source schema fails only at read time against a real server, so check here
// that the model fits.
func TestDataSourceModelFitsSchema(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewRuleDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	site := ruleTypeSite
	for _, rule := range []*models.ProxyRule{
		{Id: "api", Domain: "api.example.com", Type: apiRuleType, Status: "verified"},
		{Id: "site", Domain: "www.example.com", Type: "deployment", DeploymentResourceType: &site, DeploymentResourceId: "web", DeploymentVcsProviderBranch: "main"},
	} {
		model := ruleResourceModel{Domain: types.StringValue(rule.Domain), ProjectID: types.StringValue("project")}
		mapRuleToState(rule, &model)
		state := tfsdk.State{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
		}
		if diags := state.Set(ctx, &model); diags.HasError() {
			t.Errorf("%s: the model does not fit the schema: %v", rule.Id, diags)
		}
	}
}
