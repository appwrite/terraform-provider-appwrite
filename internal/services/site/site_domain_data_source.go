package site

import (
	"context"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/query"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource              = &siteDomainDataSource{}
	_ datasource.DataSourceWithConfigure = &siteDomainDataSource{}
)

// NOTE(pulumi): added for the Pulumi bridge so site domains (which live
// in the Rules service, not on the Site resource) are exposed as outputs.
// Not part of upstream terraform-provider-appwrite v2.9.0.
var (
	siteDomainDataSourceName   = "appwrite_site_domain data source"
	siteDomainDataSourceScopes = []string{"rules.read"}
)

type siteDomainDataSource struct {
	clients *common.AppwriteClients
}

type siteDomainDataSourceModel struct {
	ID            types.String `tfsdk:"id"`
	SiteID        types.String `tfsdk:"site_id"`
	DeploymentID  types.String `tfsdk:"deployment_id"`
	ProjectID     types.String `tfsdk:"project_id"`
	Domain        types.String `tfsdk:"domain"`
	PreviewDomain types.String `tfsdk:"preview_domain"`
	Status        types.String `tfsdk:"status"`
}

func NewSiteDomainDataSource() datasource.DataSource {
	return &siteDomainDataSource{}
}

func (d *siteDomainDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_site_domain"
}

func (d *siteDomainDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the generated domain rule for an Appwrite site. With no deployment_id, returns the domain of the site's most recent deployment rule.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The domain rule ID.",
				Computed:    true,
			},
			"site_id": schema.StringAttribute{
				Description: "The site ID the domain rule belongs to.",
				Required:    true,
			},
			"deployment_id": schema.StringAttribute{
				Description: "The deployment ID to look up. When omitted, the most recent deployment rule for the site is returned.",
				Optional:    true,
				Computed:    true,
			},
			"project_id": schema.StringAttribute{
				Description: "The Appwrite project ID. Defaults to the provider-level project_id.",
				Optional:    true,
				Computed:    true,
			},
			"domain": schema.StringAttribute{
				Description: "The generated domain hostname for the site: the production (manual trigger) rule when one exists, otherwise the newest deployment's preview domain. E.g. `<id>.appwrite.network`.",
				Computed:    true,
			},
			"preview_domain": schema.StringAttribute{
				Description: "The generated domain hostname of the site's most recent deployment rule (per-deployment preview URL). Empty when no deployment rule exists.",
				Computed:    true,
			},
			"status": schema.StringAttribute{
				Description: "The domain rule status.",
				Computed:    true,
			},
		},
	}
}

func (d *siteDomainDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *siteDomainDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config siteDomainDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID := config.ProjectID.ValueString()
	if projectID == "" {
		projectID = d.clients.ProjectID
	}
	if projectID == "" {
		resp.Diagnostics.AddError(
			"Missing project ID",
			"Set project_id on the data source or project_id on the provider.",
		)
		return
	}
	if err := common.ValidateProjectCredential(d.clients, siteDomainDataSourceName, siteDomainDataSourceScopes...); err != nil {
		resp.Diagnostics.AddError("Unsupported Appwrite credential", err.Error())
		return
	}

	svc := appwrite.NewProxy(d.clients.ClientForProject(projectID))
	siteID := config.SiteID.ValueString()
	listRules := func(queries []string) ([]models.ProxyRule, error) {
		list, err := svc.ListRules(svc.WithListRulesQueries(queries))
		if err != nil {
			return nil, err
		}
		return list.Rules, nil
	}

	// Prefer a production ("manual" trigger) domain rule, which always
	// serves the active deployment; fall back to the newest
	// per-deployment preview rule. All queries restrict to site rules:
	// functions share the deploymentResourceId space, so an unfiltered
	// lookup could return a function deployment's domain.
	siteQueries := func(extra ...string) []string {
		queries := []string{
			query.Equal("deploymentResourceId", siteID),
			query.Equal("deploymentResourceType", "site"),
		}
		return append(queries, extra...)
	}

	var rules []models.ProxyRule
	var err error
	if deploymentID := config.DeploymentID.ValueString(); deploymentID != "" {
		rules, err = listRules(siteQueries(
			query.Equal("deploymentId", deploymentID),
		))
	} else {
		rules, err = listRules(siteQueries(
			query.Equal("trigger", "manual"),
			query.OrderDesc("$createdAt"),
			query.Limit(1),
		))
		if err == nil && len(rules) == 0 {
			rules, err = listRules(siteQueries(
				query.OrderDesc("$createdAt"),
				query.Limit(1),
			))
		}
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading site domain", common.FormatErrorWithAuthGuidance(err,
			common.ProjectCredentialGuidance(siteDomainDataSourceName, siteDomainDataSourceScopes...)))
		return
	}
	if len(rules) == 0 {
		resp.Diagnostics.AddError(
			"Domain rule not found",
			fmt.Sprintf("No domain rule found for site %q (deployment %q). Deploy the site first, then read its domain.", siteID, config.DeploymentID.ValueString()),
		)
		return
	}

	rule := rules[0]
	previewDomain := types.StringNull()
	if config.DeploymentID.ValueString() != "" {
		previewDomain = types.StringValue(rule.Domain)
	} else {
		previewRules, perr := listRules(siteQueries(
			query.Equal("trigger", "deployment"),
			query.OrderDesc("$createdAt"),
			query.Limit(1),
		))
		if perr != nil {
			resp.Diagnostics.AddError("Error reading site preview domain", common.FormatErrorWithAuthGuidance(perr,
				common.ProjectCredentialGuidance(siteDomainDataSourceName, siteDomainDataSourceScopes...)))
			return
		}
		if len(previewRules) > 0 {
			previewDomain = types.StringValue(previewRules[0].Domain)
		}
	}
	config.ID = types.StringValue(rule.Id)
	config.ProjectID = types.StringValue(projectID)
	config.DeploymentID = types.StringValue(rule.DeploymentId)
	config.Domain = types.StringValue(rule.Domain)
	config.PreviewDomain = previewDomain
	config.Status = types.StringValue(rule.Status)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
