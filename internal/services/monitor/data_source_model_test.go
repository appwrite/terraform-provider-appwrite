package monitor

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The data source fills its state from the resource's mapToState. A field
// added to one and not the other fails only at read time against a real
// server, so check here that what it reads fits its schema.
func TestDataSourceModelFitsSchema(t *testing.T) {
	ctx := t.Context()

	schemaResp := &datasource.SchemaResponse{}
	NewMonitorDataSource().Schema(ctx, datasource.SchemaRequest{}, schemaResp)
	if diags := schemaResp.Schema.ValidateImplementation(ctx); diags.HasError() {
		t.Fatalf("invalid schema: %v", diags)
	}

	method := "GET"
	for _, monitor := range []*models.Monitor{
		{
			Id: "api", Type: typeHTTP, Name: "API", Url: "https://example.com", Method: &method,
			Headers: map[string]any{"Authorization": "Bearer secret"}, Notify: []string{"owner"},
			Rules: []string{`{"method":"greaterThan","attribute":"latency","values":[500]}`},
		},
		{Id: "db", Type: typeTCP, Name: "Database", Host: "db.example.com", Port: 5432},
	} {
		model, diags := dataSourceModel(ctx, monitor, "project")
		if diags.HasError() {
			t.Fatalf("%s: mapping: %v", monitor.Id, diags)
		}
		state := tfsdk.State{
			Schema: schemaResp.Schema,
			Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
		}
		if diags := state.Set(ctx, &model); diags.HasError() {
			t.Errorf("%s: the model does not fit the schema: %v", monitor.Id, diags)
		}
	}
}
