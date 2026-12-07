package proxy

import (
	"context"
	"fmt"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/proxy"
	"github.com/appwrite/sdk-for-go/v7/query"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/datasourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var (
	_ datasource.DataSource                     = &ruleDataSource{}
	_ datasource.DataSourceWithConfigure        = &ruleDataSource{}
	_ datasource.DataSourceWithConfigValidators = &ruleDataSource{}
)

// The data source only reads, so it needs only the read scope.
var (
	dataSourceName     = "appwrite_proxy_rule data source"
	dataSourceScopes   = []string{"rules.read"}
	dataSourceGuidance = common.ProjectCredentialGuidance(dataSourceName, dataSourceScopes...)
)

type ruleDataSource struct {
	clients *common.AppwriteClients
}

func NewRuleDataSource() datasource.DataSource {
	return &ruleDataSource{}
}

func (d *ruleDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_proxy_rule"
}

func (d *ruleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches a custom domain proxy rule of an Appwrite project by ID or by domain.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The proxy rule ID. Exactly one of id or domain must be set.",
				Optional:    true,
				Computed:    true,
			},
			"domain": schema.StringAttribute{
				Description: "The custom domain name, such as api.example.com. Exactly one of id or domain must be set.",
				Optional:    true,
				Computed:    true,
			},
			"type": schema.StringAttribute{
				Description: "What the rule does: `site` or `function` serves that resource on the domain, `api` " +
					"serves the Appwrite API, and `redirect` redirects to `redirect_url`.",
				Computed: true,
			},
			"resource_id": schema.StringAttribute{
				Description: "The ID of the site or function served by the rule. For a `redirect` rule, the site " +
					"or function the rule is listed under. Null for `api` rules.",
				Computed: true,
			},
			"branch": schema.StringAttribute{
				Description: "The VCS branch that updates the rule automatically. Null when none does.",
				Computed:    true,
			},
			"redirect_url": schema.StringAttribute{
				Description: "The URL a `redirect` rule redirects to. Null for other types.",
				Computed:    true,
			},
			"redirect_status_code": schema.Int64Attribute{
				Description: "The HTTP status code a `redirect` rule responds with. Null for other types.",
				Computed:    true,
			},
			"redirect_resource_type": schema.StringAttribute{
				Description: "The type of the resource named by `resource_id` on a `redirect` rule: `site` or " +
					"`function`. Null for other types.",
				Computed: true,
			},
			"status": schema.StringAttribute{
				Description: "The domain verification status.",
				Computed:    true,
			},
			"logs": schema.StringAttribute{
				Description: "Domain verification or certificate generation logs.",
				Computed:    true,
			},
			"renew_at": schema.StringAttribute{
				Description: "The certificate auto-renewal timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"created_at": schema.StringAttribute{
				Description: "The rule creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The rule last update timestamp in ISO 8601 format.",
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

func (d *ruleDataSource) ConfigValidators(_ context.Context) []datasource.ConfigValidator {
	return []datasource.ConfigValidator{
		datasourcevalidator.ExactlyOneOf(path.MatchRoot("id"), path.MatchRoot("domain")),
	}
}

func (d *ruleDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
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

func (d *ruleDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config ruleResourceModel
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
	client := appwrite.NewProxy(d.clients.ClientForProject(projectID))

	var rule *models.ProxyRule
	if !config.ID.IsNull() {
		rule, err = client.GetRule(config.ID.ValueString())
	} else {
		rule, err = findRuleByDomain(client, config.Domain.ValueString())
	}
	if err != nil {
		resp.Diagnostics.AddError("Error reading proxy rule", common.FormatErrorWithAuthGuidance(err, dataSourceGuidance))
		return
	}
	if rule == nil {
		resp.Diagnostics.AddError("Proxy rule not found",
			fmt.Sprintf("No proxy rule for domain %q exists in project %q.", config.Domain.ValueString(), projectID))
		return
	}

	// A domain looked up in another case than the rule's keeps the spelling
	// the configuration gave it.
	configured := config.Domain
	config.ProjectID = types.StringValue(projectID)
	mapRuleToState(rule, &config)
	if !configured.IsNull() {
		config.Domain = configured
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}

// findRuleByDomain returns the project's rule for domain, or nil when it has
// none. Domain names are case-insensitive, so the lowercase spelling is
// matched too.
func findRuleByDomain(client *proxy.Proxy, domain string) (*models.ProxyRule, error) {
	list, err := client.ListRules(client.WithListRulesQueries([]string{
		domainQuery(domain),
		query.Limit(1),
	}))
	if err != nil {
		return nil, err
	}
	if len(list.Rules) == 0 {
		return nil, nil
	}
	return &list.Rules[0], nil
}

// domainQuery matches a rule on domain in the spelling given or in lowercase.
//
// The values are passed as []interface{} because query.Equal unwraps only that
// type: any other slice, such as a []string, is wrapped as a single value, and
// Appwrite rejects the nested list as an invalid query value.
func domainQuery(domain string) string {
	values := []interface{}{domain}
	if lower := strings.ToLower(domain); lower != domain {
		values = append(values, lower)
	}
	return query.Equal("domain", values)
}
