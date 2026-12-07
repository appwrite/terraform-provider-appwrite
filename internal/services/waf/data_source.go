package waf

import (
	"context"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

var (
	_ datasource.DataSource              = &ruleDataSource{}
	_ datasource.DataSourceWithConfigure = &ruleDataSource{}
)

// The data source only reads, so it needs only the read scope.
var (
	dataSourceName     = resourceName + " data source"
	dataSourceScopes   = []string{"wafRules.read"}
	dataSourceGuidance = common.ProjectCredentialGuidance(dataSourceName, dataSourceScopes...)
)

type ruleDataSource struct {
	clients *common.AppwriteClients
}

func NewRuleDataSource() datasource.DataSource {
	return &ruleDataSource{}
}

func (d *ruleDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_waf_rule"
}

func (d *ruleDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	computedString := func(description string) schema.StringAttribute {
		return schema.StringAttribute{Description: description, Computed: true}
	}
	computedInt64 := func(description string) schema.Int64Attribute {
		return schema.Int64Attribute{Description: description, Computed: true}
	}

	resp.Schema = schema.Schema{
		Description: "Fetches a web application firewall (WAF) rule on an Appwrite Cloud project by ID.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The rule ID.",
				Required:    true,
			},
			"type":          computedString("What the rule does with a request it matches: bypass, challenge, deny, rateLimit or redirect."),
			"name":          computedString("The rule name."),
			"description":   computedString("A description of the rule. Null when it has none."),
			"resource_type": computedString("What the rule applies to: api, functions or sites."),
			"resource_id":   computedString("The ID of the function or site the rule applies to. Null for api rules."),
			"priority":      computedInt64("The evaluation order. Rules with lower values are evaluated first."),
			"enabled": schema.BoolAttribute{
				Description: "Whether the rule is enforced.",
				Computed:    true,
			},
			"conditions": schema.ListAttribute{
				Description: "The conditions a request must all meet for the rule to match, each a JSON object. " +
					"Null when the rule matches every request.",
				Computed:    true,
				ElementType: types.StringType,
			},
			"challenge_type":  computedString("The challenge a matching visitor must pass. Null except on challenge rules."),
			"difficulty":      computedInt64("The challenge difficulty. Null except on challenge rules."),
			"ttl":             computedInt64("How long, in seconds, a visitor who passed the challenge is let through. Null except on challenge rules."),
			"limit":           computedInt64("The number of matching requests allowed per interval. Null except on rateLimit rules."),
			"interval":        computedInt64("The rate limit interval in seconds. Null except on rateLimit rules."),
			"key":             computedString("What requests are counted by: ip or userId. Null except on rateLimit rules."),
			"strategy":        computedString("How requests are counted: fixedWindow, slidingWindow or tokenBucket. Null except on rateLimit rules."),
			"max_bucket_size": computedInt64("The largest burst a tokenBucket rule allows, in requests. Null unless strategy is tokenBucket."),
			"location":        computedString("Where a redirect rule sends matching requests. Null except on redirect rules."),
			"status_code":     computedInt64("The HTTP status a redirect rule responds with. Null except on redirect rules."),
			"created_at":      computedString("The rule creation timestamp in ISO 8601 format."),
			"updated_at":      computedString("The rule last update timestamp in ISO 8601 format."),
			"project_id": schema.StringAttribute{
				Description: common.ProjectIDDescription,
				Optional:    true,
				Computed:    true,
			},
		},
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
	client := appwrite.NewWaf(d.clients.ClientForProject(projectID))

	response, err := client.GetRule(config.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading WAF rule", formatErrorWithGuidance(err, dataSourceGuidance))
		return
	}
	rule, err := decodeRule(response)
	if err != nil {
		resp.Diagnostics.AddError("Error reading WAF rule", err.Error())
		return
	}

	config.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapRuleToState(ctx, rule, &config)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &config)...)
}
