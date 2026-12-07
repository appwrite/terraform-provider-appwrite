package project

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
	_ datasource.DataSource              = &projectDataSource{}
	_ datasource.DataSourceWithConfigure = &projectDataSource{}
)

// The data source only reads, so it needs only the read scope.
var (
	projectDataSourceName   = "appwrite_project data source"
	projectDataSourceScopes = []string{"projects.read"}
)

type projectDataSource struct {
	clients *common.AppwriteClients
}

func NewProjectDataSource() datasource.DataSource {
	return &projectDataSource{}
}

func (d *projectDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project"
}

func (d *projectDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches an Appwrite project within an organization by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The project ID.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The project name.",
				Computed:    true,
			},
			"region": schema.StringAttribute{
				Description: "The region where the project is hosted.",
				Computed:    true,
			},
			"organization_id": schema.StringAttribute{
				Description: common.OrganizationIDDescription,
				Optional:    true,
				Computed:    true,
			},
			"team_id": schema.StringAttribute{
				Description: "The ID of the team that owns the project.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The project status.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The project creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The project last update timestamp in ISO 8601 format.",
				Computed:    true,
			},
		},
	}
}

func (d *projectDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *projectDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config projectResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organizationID, err := common.ResolveOrganizationID(d.clients, config.OrganizationID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving organization ID", err.Error())
		return
	}
	if err := common.ValidateOrganizationCredential(d.clients, projectDataSourceName, projectDataSourceScopes...); err != nil {
		resp.Diagnostics.AddError("Unsupported Appwrite credential", err.Error())
		return
	}
	client := appwrite.NewOrganization(d.clients.ClientForOrganization(organizationID))

	found, err := client.GetProject(config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading project", common.FormatErrorWithAuthGuidance(err,
			common.OrganizationCredentialGuidance(projectDataSourceName, projectDataSourceScopes...)))
		return
	}

	config.OrganizationID = types.StringValue(organizationID)
	mapProjectToState(found, &config)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
