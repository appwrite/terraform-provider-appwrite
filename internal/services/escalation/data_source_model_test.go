package escalation

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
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
	NewEscalationDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	model := escalationResourceModel{ID: types.StringValue("on-call"), OrganizationID: types.StringValue("org")}
	escalation := &models.Escalation{
		Id: "on-call", Name: "On call", Repeat: 1,
		Steps: []models.EscalationStep{{Delay: 0, Roles: []string{"owner"}}, {Delay: 900, UserIds: []string{"user"}}},
	}
	if diags := mapToState(ctx, escalation, &model); diags.HasError() {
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
