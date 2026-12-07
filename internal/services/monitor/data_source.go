package monitor

import (
	"context"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &monitorDataSource{}
	_ datasource.DataSourceWithConfigure = &monitorDataSource{}
)

// The data source only reads, so it needs only the read scope.
var dataSourceScopes = []string{"monitors.read"}

type monitorDataSource struct {
	clients *common.AppwriteClients
}

// monitorDataSourceModel is the resource's model without headers: they often
// carry a token, and the resource only ever writes them.
type monitorDataSourceModel struct {
	ID           types.String `tfsdk:"id"`
	Type         types.String `tfsdk:"type"`
	Name         types.String `tfsdk:"name"`
	Rules        types.List   `tfsdk:"rules"`
	Interval     types.Int64  `tfsdk:"interval"`
	Timeout      types.Int64  `tfsdk:"timeout"`
	Cooldown     types.Int64  `tfsdk:"cooldown"`
	Enabled      types.Bool   `tfsdk:"enabled"`
	Notify       types.List   `tfsdk:"notify"`
	Severity     types.String `tfsdk:"severity"`
	EscalationID types.String `tfsdk:"escalation_id"`
	URL          types.String `tfsdk:"url"`
	Method       types.String `tfsdk:"method"`
	Body         types.String `tfsdk:"body"`
	Domain       types.String `tfsdk:"domain"`
	Record       types.String `tfsdk:"record"`
	Resolver     types.String `tfsdk:"resolver"`
	Host         types.String `tfsdk:"host"`
	Port         types.Int64  `tfsdk:"port"`
	TLSMode      types.String `tfsdk:"tls_mode"`
	Window       types.Int64  `tfsdk:"window"`
	Status       types.String `tfsdk:"status"`
	CreatedAt    types.String `tfsdk:"created_at"`
	UpdatedAt    types.String `tfsdk:"updated_at"`
	ProjectID    types.String `tfsdk:"project_id"`
}

// fromResourceModel copies what mapToState read, so the data source and the
// resource read every field the same way.
func fromResourceModel(m monitorResourceModel) monitorDataSourceModel {
	return monitorDataSourceModel{
		ID:           m.ID,
		Type:         m.Type,
		Name:         m.Name,
		Rules:        m.Rules,
		Interval:     m.Interval,
		Timeout:      m.Timeout,
		Cooldown:     m.Cooldown,
		Enabled:      m.Enabled,
		Notify:       m.Notify,
		Severity:     m.Severity,
		EscalationID: m.EscalationID,
		URL:          m.URL,
		Method:       m.Method,
		Body:         m.Body,
		Domain:       m.Domain,
		Record:       m.Record,
		Resolver:     m.Resolver,
		Host:         m.Host,
		Port:         m.Port,
		TLSMode:      m.TLSMode,
		Window:       m.Window,
		Status:       m.Status,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
		ProjectID:    m.ProjectID,
	}
}

func NewMonitorDataSource() datasource.DataSource {
	return &monitorDataSource{}
}

func (d *monitorDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_monitor"
}

func (d *monitorDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches a monitor on an Appwrite project by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The monitor ID.",
				Required:    true,
			},
			"type": schema.StringAttribute{
				Description: "What the monitor checks: http, dns, tcp, smtp or usage.",
				Computed:    true,
			},
			"name": schema.StringAttribute{
				Description: "The monitor name.",
				Computed:    true,
			},
			"rules": schema.ListAttribute{
				Description: "Rules that must all hold for the monitor to fire, each a JSON query string as the " +
					"server stores it. Null when the monitor has none.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"interval": schema.Int64Attribute{
				Description: "Seconds between two checks of a probe monitor. Null for usage monitors.",
				Computed:    true,
			},
			"timeout": schema.Int64Attribute{
				Description: "Seconds a probe monitor's check may take before it fails. Null for usage monitors.",
				Computed:    true,
			},
			"cooldown": schema.Int64Attribute{
				Description: "Minimum seconds between two team notifications of the monitor firing.",
				Computed:    true,
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the monitor is evaluated.",
				Computed:    true,
			},
			"notify": schema.ListAttribute{
				Description: "Organization roles whose confirmed members are notified when the monitor fires and " +
					"resolves. Not used while escalation_id is set.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"severity": schema.StringAttribute{
				Description: "How urgent the monitor's alerts are: info, warning, error or critical.",
				Computed:    true,
			},
			"escalation_id": schema.StringAttribute{
				Description: "The ID of the organization escalation the monitor notifies through. Empty when it " +
					"notifies the notify roles instead.",
				Computed: true,
			},
			"url": schema.StringAttribute{
				Description: "The URL an http monitor requests. Null for other types.",
				Computed:    true,
			},
			"method": schema.StringAttribute{
				Description: "The HTTP method an http monitor requests the URL with. Null for other types.",
				Computed:    true,
			},
			"body": schema.StringAttribute{
				Description: "The request body an http monitor sends. Null when it sends none, and for other types.",
				Computed:    true,
			},
			"domain": schema.StringAttribute{
				Description: "The domain a dns monitor queries. Null for other types.",
				Computed:    true,
			},
			"record": schema.StringAttribute{
				Description: "The record type a dns monitor queries. Null for other types.",
				Computed:    true,
			},
			"resolver": schema.StringAttribute{
				Description: "The resolver a dns monitor queries. Null when it uses the server's resolver, and for " +
					"other types.",
				Computed: true,
			},
			"host": schema.StringAttribute{
				Description: "The hostname or IP address a tcp or smtp monitor connects to. Null for other types.",
				Computed:    true,
			},
			"port": schema.Int64Attribute{
				Description: "The port a tcp or smtp monitor connects to. Null for other types.",
				Computed:    true,
			},
			"tls_mode": schema.StringAttribute{
				Description: "How an smtp monitor secures the connection. Null for other types.",
				Computed:    true,
			},
			"window": schema.Int64Attribute{
				Description: "Seconds a usage monitor sums a counter metric over. Null for other types.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "Whether the monitor is firing, as of its last evaluation.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The monitor creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The monitor last update timestamp in ISO 8601 format.",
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

func (d *monitorDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *monitorDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config monitorDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(d.clients, config.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	dataSourceName := resourceName + " data source"
	if err := common.ValidateProjectCredential(d.clients, dataSourceName, dataSourceScopes...); err != nil {
		resp.Diagnostics.AddError("Invalid credential", err.Error())
		return
	}
	client := appwrite.NewMonitors(d.clients.ClientForProject(projectID))

	monitor, err := client.Get(config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading monitor",
			common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(dataSourceName, dataSourceScopes...)))
		return
	}

	config, diags := dataSourceModel(ctx, monitor, projectID)
	resp.Diagnostics.Append(diags...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// dataSourceModel reads monitor with the resource's mapToState. Starting from
// an empty model reads back every rule the monitor has, as an import does.
func dataSourceModel(ctx context.Context, monitor *models.Monitor, projectID string) (monitorDataSourceModel, diag.Diagnostics) {
	state := monitorResourceModel{
		Rules:     types.ListNull(types.StringType),
		ProjectID: types.StringValue(projectID),
	}
	diags := mapToState(ctx, monitor, &state)
	return fromResourceModel(state), diags
}
