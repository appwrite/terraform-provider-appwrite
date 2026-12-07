package escalation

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
	_ datasource.DataSource              = &escalationDataSource{}
	_ datasource.DataSourceWithConfigure = &escalationDataSource{}
)

// The data source only reads, so it needs only the read scope.
var (
	dataSourceName   = resourceName + " data source"
	dataSourceScopes = []string{"escalations.read"}
)

type escalationDataSource struct {
	clients *common.AppwriteClients
}

func NewEscalationDataSource() datasource.DataSource {
	return &escalationDataSource{}
}

func (d *escalationDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_escalation"
}

func (d *escalationDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches an escalation of an Appwrite organization by ID: who a monitor's firing alert " +
			"notifies, step by step, until a member acknowledges it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The escalation ID.",
				Required:    true,
			},
			"name": schema.StringAttribute{
				Description: "The escalation name.",
				Computed:    true,
			},
			"steps": schema.ListNestedAttribute{
				Description: "The steps notified in order while nobody acknowledges the alert.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"delay": schema.Int64Attribute{
							Description: "Seconds to wait before notifying this step: after the alert fires " +
								"for the first step, after the previous step for the others.",
							Computed: true,
						},
						"roles": schema.ListAttribute{
							Description: "Organization roles whose confirmed members this step notifies.",
							Computed:    true,
							ElementType: types.StringType,
						},
						"user_ids": schema.ListAttribute{
							Description: "IDs of organization members this step notifies whatever their role.",
							Computed:    true,
							ElementType: types.StringType,
						},
					},
				},
			},
			"repeat": schema.Int64Attribute{
				Description: "How many more times the steps run from the first while nobody acknowledges the alert.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The escalation creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The escalation last update timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"organization_id": schema.StringAttribute{
				Description: common.OrganizationIDDescription,
				Optional:    true,
				Computed:    true,
			},
		},
	}
}

func (d *escalationDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *escalationDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config escalationResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	organizationID, err := common.ResolveOrganizationID(d.clients, config.OrganizationID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving organization ID", err.Error())
		return
	}
	if err := common.ValidateOrganizationCredential(d.clients, dataSourceName, dataSourceScopes...); err != nil {
		resp.Diagnostics.AddError("Invalid credential", err.Error())
		return
	}
	client := appwrite.NewOrganization(d.clients.ClientForOrganization(organizationID))

	escalation, err := client.GetEscalation(config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading escalation",
			common.FormatErrorWithAuthGuidance(err, common.OrganizationCredentialGuidance(dataSourceName, dataSourceScopes...)))
		return
	}

	config.OrganizationID = types.StringValue(organizationID)
	resp.Diagnostics.Append(mapToState(ctx, escalation, &config)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
