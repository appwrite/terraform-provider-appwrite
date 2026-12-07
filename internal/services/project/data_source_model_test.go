package project

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The data source fills the resource's model with the resource's
// mapProjectToState. An attribute added to the resource but not to the data
// source schema fails only at read time against a real server, so check here
// that the model fits.
func TestProjectDataSourceModelFitsSchema(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewProjectDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	model := projectResourceModel{OrganizationID: types.StringValue("org")}
	mapProjectToState(&models.Project{Id: "app", Name: "App", Region: "fra", TeamId: "org", Status: "active"}, &model)
	state := tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}
	if diags := state.Set(ctx, &model); diags.HasError() {
		t.Errorf("the model does not fit the schema: %v", diags)
	}
}
