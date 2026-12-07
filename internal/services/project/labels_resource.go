package project

import (
	"context"
	"fmt"
	"regexp"
	"sort"

	"github.com/appwrite/sdk-for-go/v7/models"
	sdkproject "github.com/appwrite/sdk-for-go/v7/project"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

const labelsResourceName = "appwrite_project_labels"

// The labels route sits behind the project scopes. appwrite_project cannot
// set labels: the organization route it uses takes only the name, and the
// labels route does not accept an organization key.
var labelsScopes = []string{scopeProjectRead, scopeProjectWrite}

// projectLabelPattern is the route's rule for one label: 1 to 36 ASCII
// letters and digits.
var projectLabelPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,36}$`)

// maxProjectLabels is APP_LIMIT_ARRAY_LABELS_SIZE.
const maxProjectLabels = 1000

var (
	_ resource.Resource                = &labelsResource{}
	_ resource.ResourceWithConfigure   = &labelsResource{}
	_ resource.ResourceWithImportState = &labelsResource{}
)

type labelsResource struct {
	clients *common.AppwriteClients
}

type labelsResourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Labels    types.Set    `tfsdk:"labels"`
}

func NewLabelsResource() resource.Resource {
	return &labelsResource{}
}

func (r *labelsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_labels"
}

func (r *labelsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a project's labels, which the Console and the organization's project list can filter " +
			"projects by. Every project has a list of labels, empty at first, so creating this resource replaces " +
			"it rather than creating anything, and destroying it empties it. Use one per project: two would " +
			"overwrite each other.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   projectIDDescription,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": common.ProjectIDAttribute(),
			"labels": schema.SetAttribute{
				Description: fmt.Sprintf("The project's labels, replacing any it has. Each is 1 to 36 letters "+
					"and digits, and a project can have up to %d. An empty set removes them all.", maxProjectLabels),
				Required:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtMost(maxProjectLabels),
					setvalidator.ValueStringsAre(stringvalidator.RegexMatches(projectLabelPattern,
						"must be 1 to 36 letters and digits")),
				},
			},
		},
	}
}

func (r *labelsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	clients, ok := req.ProviderData.(*common.AppwriteClients)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *common.AppwriteClients, got: %T", req.ProviderData))
		return
	}
	r.clients = clients
}

func (r *labelsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan labelsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *labelsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan labelsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// apply replaces the project's labels with the planned ones.
func (r *labelsResource) apply(ctx context.Context, plan *labelsResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	projectID, client, ok := r.client(plan.ProjectID, &diags)
	if !ok {
		return diags
	}
	labels := []string{}
	diags.Append(plan.Labels.ElementsAs(ctx, &labels, false)...)
	if diags.HasError() {
		return diags
	}
	// Sorted so the request does not depend on the set's iteration order.
	sort.Strings(labels)

	updated, err := client.UpdateLabels(labels)
	if err != nil {
		diags.AddError("Error updating project labels", r.formatError(err))
		return diags
	}
	plan.ProjectID = types.StringValue(projectID)
	diags.Append(mapLabelsToState(ctx, updated, plan)...)
	return diags
}

func (r *labelsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state labelsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	current, err := client.Get()
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading project labels", r.formatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapLabelsToState(ctx, current, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete removes every label, which is what a new project has.
func (r *labelsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state labelsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	if _, err := client.UpdateLabels([]string{}); err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error removing project labels", r.formatError(err))
	}
}

func (r *labelsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProjectSettings(ctx, req, resp)
}

func (r *labelsResource) client(configured types.String, diags *diag.Diagnostics) (string, *sdkproject.Project, bool) {
	projectID, err := common.ResolveProjectID(r.clients, configured)
	if err != nil {
		diags.AddError("Missing project_id", err.Error())
		return "", nil, false
	}
	client, err := projectSettingsClient(r.clients, labelsResourceName, projectID, labelsScopes...)
	if err != nil {
		diags.AddError("Unsupported Appwrite credential", err.Error())
		return "", nil, false
	}
	return projectID, client, true
}

func (r *labelsResource) formatError(err error) string {
	return common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(labelsResourceName, labelsScopes...))
}

// mapLabelsToState copies the project's labels into the model. The route
// drops duplicates and keeps order, neither of which a set can show.
func mapLabelsToState(ctx context.Context, p *models.Project, model *labelsResourceModel) diag.Diagnostics {
	labels := p.Labels
	if labels == nil {
		labels = []string{}
	}
	set, diags := types.SetValueFrom(ctx, types.StringType, labels)
	model.ID = types.StringValue(p.Id)
	model.Labels = set
	return diags
}
