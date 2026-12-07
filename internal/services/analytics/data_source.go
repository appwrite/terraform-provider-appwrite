package analytics

import (
	"context"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &propertyDataSource{}
	_ datasource.DataSourceWithConfigure = &propertyDataSource{}
)

// The data source only reads, so it needs only the read scope.
var (
	dataSourceName   = "appwrite_analytics_property data source"
	dataSourceScopes = []string{"analytics.read"}
)

type propertyDataSource struct {
	clients *common.AppwriteClients
}

func NewPropertyDataSource() datasource.DataSource {
	return &propertyDataSource{}
}

func (d *propertyDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_analytics_property"
}

func (d *propertyDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches an analytics property on an Appwrite Cloud project by ID: one website, app or " +
			"agent whose events the project collects.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The property ID, which clients name when they send an event.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The property name.",
				Computed:    true,
			},
			"type": schema.StringAttribute{
				Description: "The kind of product the property tracks: `web`, `mobile` or `agent`.",
				Computed:    true,
			},
			"domain": schema.StringAttribute{
				Description: "The primary domain tracked. Empty when the property has none.",
				Computed:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the property accepts events.",
				Computed:    true,
			},
			"allowed_origins": schema.ListAttribute{
				Description: "The origins allowed to send events. `[\"*\"]` allows all.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"identify_users": schema.BoolAttribute{
				Description: "Whether events sent from a client session record the signed-in user's ID.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The property creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The property last update timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"project_id": schema.StringAttribute{
				Description: common.ProjectIDDescription,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

func (d *propertyDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	clients, ok := req.ProviderData.(*common.AppwriteClients)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected *common.AppwriteClients, got: %T", req.ProviderData),
		)
		return
	}
	d.clients = clients
}

func (d *propertyDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config propertyResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(d.clients, config.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	if err := common.ValidateProjectCredential(d.clients, dataSourceName, dataSourceScopes...); err != nil {
		resp.Diagnostics.AddError("Unsupported Appwrite credential", err.Error())
		return
	}
	client := appwrite.NewAnalytics(d.clients.ClientForProject(projectID))

	property, err := client.GetProperty(config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading analytics property",
			common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(dataSourceName, dataSourceScopes...)))
		return
	}

	config.ProjectID = types.StringValue(projectID)
	mapToState(ctx, property, &config, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
