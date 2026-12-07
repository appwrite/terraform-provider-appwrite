package analytics

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The data source fills the resource's model with the resource's mapToState.
// An attribute added to the resource but not to the data source schema fails
// only at read time against a real server, so check here that the model fits.
func TestDataSourceModelFitsSchema(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewPropertyDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	var diags diag.Diagnostics
	model := propertyResourceModel{ID: types.StringValue("site"), ProjectID: types.StringValue("project")}
	mapToState(ctx, &models.AnalyticsProperty{
		Id: "site", Name: "Site", Type: typeWeb, Domain: "example.com", Enabled: true,
		AllowedOrigins: []string{"*"},
	}, &model, &diags)
	if diags.HasError() {
		t.Fatalf("mapping: %v", diags)
	}
	state := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Errorf("the model does not fit the schema: %v", diags)
	}
}
