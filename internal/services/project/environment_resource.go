package project

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/appwrite/sdk-for-go/v7/models"
	sdkproject "github.com/appwrite/sdk-for-go/v7/project"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

const environmentResourceName = "appwrite_project_environment"

// Environments are created, renamed and deleted under project.write and read
// under project.read, on the project they belong to.
var environmentScopes = []string{scopeProjectRead, scopeProjectWrite}

// environmentIDPattern is Appwrite's ProjectId rule: lowercase letters,
// digits and hyphens, not starting with a hyphen, at most 36 characters.
var environmentIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,35}$`)

// environmentResources are the resource types an environment can copy from
// its project, from PROJECT_ENVIRONMENT_RESOURCES in Appwrite Cloud. Keys,
// webhooks, domain rules, messages and backup policies are not among them.
var environmentResources = []string{
	"user", "team", "membership", "auth-methods", "policies", "oauth2-provider",
	"database", "documentsdb", "vectorsdb", "table", "collection", "column", "attribute", "index", "row", "document",
	"bucket", "file",
	"function", "environment-variable", "deployment", "site", "site-variable", "site-deployment",
	"provider", "topic", "subscriber",
	"platform", "smtp", "project-variable", "project-protocols", "project-labels", "project-services",
	"project-email-template",
}

// Limits on the users of an environment, from PROJECT_ENVIRONMENT_USERS_LIMIT
// and PROJECT_ENVIRONMENT_USERS_COPY_LIMIT.
const (
	environmentUsersLimit     = 100
	environmentUsersCopyLimit = 90
)

var (
	_ resource.Resource                = &environmentResource{}
	_ resource.ResourceWithConfigure   = &environmentResource{}
	_ resource.ResourceWithImportState = &environmentResource{}
)

type environmentResource struct {
	clients *common.AppwriteClients
}

type environmentResourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Name      types.String `tfsdk:"name"`
	Resources types.Set    `tfsdk:"resources"`
	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

func NewEnvironmentResource() resource.Resource {
	return &environmentResource{}
}

func (r *environmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_environment"
}

func (r *environmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an environment of a project, such as staging: a separate project in the same " +
			"organization and region, with its own resources and users, billed under the project it belongs to. " +
			"Appwrite Cloud only.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The environment ID, unique within the project, such as `staging`. Requests act in " +
					"the environment when they send the project's ID in the `X-Appwrite-Project` header and this " +
					"one in `X-Appwrite-Environment`. Lowercase letters, digits and hyphens, not starting with a " +
					"hyphen, at most 36 characters. Generated when left out. " + common.ForcesReplacementNote,
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
					stringplanmodifier.UseStateForUnknown(),
				},
				Validators: []validator.String{
					stringvalidator.RegexMatches(environmentIDPattern,
						"must be 1 to 36 lowercase letters, digits and hyphens, and must not start with a hyphen"),
				},
			},
			"project_id": common.ProjectIDAttribute(),
			"name": schema.StringAttribute{
				Description: "The environment name.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 128)},
			},
			"resources": schema.SetAttribute{
				Description: "The types of resource to copy from the project when the environment is created: " +
					"`" + strings.Join(environmentResources, "`, `") + "`. A structural type such as `database` " +
					"or `bucket` copies the structure and its settings; `row`, `file`, `user`, `membership`, " +
					"`deployment` and `site-deployment` copy what it holds. " +
					fmt.Sprintf("`user` copies the %d newest users only, so an environment, which can hold %d, ", environmentUsersCopyLimit, environmentUsersLimit) +
					"keeps room for test accounts; the memberships of users left behind are not copied. The copy " +
					"runs in the background after the environment is created, so the apply finishes before it " +
					"does. Left out, the environment starts empty. The copy is only made at creation, so " +
					"changing this on an environment Terraform created forces a new resource to be created, " +
					"which deletes the environment and copies the project again. On an imported environment, " +
					"setting it is recorded without copying anything.",
				Optional:    true,
				ElementType: types.StringType,
				PlanModifiers: []planmodifier.Set{
					setplanmodifier.RequiresReplaceIf(
						resourcesRequireReplace,
						"Changing this on an environment Terraform created forces a new resource to be created, "+
							"because the copy is made only at creation.",
						"Changing this on an environment Terraform created forces a new resource to be created, "+
							"because the copy is made only at creation.",
					),
				},
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf(environmentResources...)),
				},
			},
			"created_at": schema.StringAttribute{
				Description:   "The environment creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Description: "The environment last update timestamp in ISO 8601 format.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					common.UseStateForUnknownUnlessUpdating(),
				},
			},
		},
	}
}

// resourcesRequireReplace replaces an environment whose resources change
// after Terraform created it with them. An imported environment has none in
// state, since Appwrite does not report what an environment was copied
// with; setting them there would otherwise plan the environment's deletion
// for a copy that already happened, or never will.
func resourcesRequireReplace(_ context.Context, req planmodifier.SetRequest, resp *setplanmodifier.RequiresReplaceIfFuncResponse) {
	resp.RequiresReplace = !req.StateValue.IsNull() && !req.StateValue.Equal(req.PlanValue)
}

func (r *environmentResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *environmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	environmentID := plan.ID.ValueString()
	// A generated ID cannot belong to an environment already, so only one
	// chosen in the configuration needs looking up. Anything but a clean
	// not-found counts as taken: adopting by mistake gets the environment
	// deleted on the next apply.
	existedBefore := false
	if plan.ID.IsNull() || plan.ID.IsUnknown() {
		environmentID = id.Unique()
	} else if _, err := client.GetEnvironment(environmentID); !common.IsNotFoundError(err) {
		existedBefore = true
	}
	copyRequested := false
	var opts []sdkproject.CreateEnvironmentOption
	if !plan.Resources.IsNull() && !plan.Resources.IsUnknown() {
		var resources []string
		resp.Diagnostics.Append(plan.Resources.ElementsAs(ctx, &resources, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		sort.Strings(resources)
		copyRequested = len(resources) > 0
		opts = append(opts, client.WithCreateEnvironmentResources(resources))
	}
	plan.ProjectID = types.StringValue(projectID)

	created, err := client.CreateEnvironment(environmentID, plan.Name.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error creating project environment", r.formatError(err))
		// Appwrite creates the environment before it queues the copy, and
		// fails the request with a general_server_error if the copy cannot be
		// queued. Saving what was created marks it tainted, so the next apply
		// deletes it and creates it again, as the error asks, instead of
		// failing on its ID.
		//
		// Only an environment this request must have created is saved: one
		// that was absent before it, after a request that asked for a copy
		// and failed the way a copy that was not queued fails. Any other
		// environment under the ID is someone else's, and saving it would
		// have the next apply delete it with its resources and users.
		if !existedBefore && copyRequested && common.ErrorType(err) == "general_server_error" {
			if existing, getErr := client.GetEnvironment(environmentID); getErr == nil {
				mapEnvironmentToState(existing, &plan)
				resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
			}
		}
		return
	}

	mapEnvironmentToState(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *environmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	environment, err := client.GetEnvironment(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading project environment", r.formatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	mapEnvironmentToState(environment, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update renames the environment. resources only reaches here when it is set
// on an imported environment, and is then recorded as planned.
func (r *environmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan environmentResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	updated, err := client.UpdateEnvironment(plan.ID.ValueString(), plan.Name.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error updating project environment", r.formatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	mapEnvironmentToState(updated, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// Delete deletes the environment with every resource and user in it.
// Appwrite removes the environment at once and its data in the background.
func (r *environmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	if _, err := client.DeleteEnvironment(state.ID.ValueString()); err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting project environment", r.formatError(err))
	}
}

// ImportState takes environment_id, or project_id/environment_id for an
// environment of a project other than the provider's.
func (r *environmentResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	parts := strings.Split(req.ID, "/")
	switch {
	case len(parts) == 1 && parts[0] != "":
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	case len(parts) == 2 && parts[0] != "" && parts[1] != "":
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	default:
		resp.Diagnostics.AddError("Invalid import ID",
			fmt.Sprintf("Expected environment_id or project_id/environment_id, got: %q", req.ID))
	}
}

func (r *environmentResource) client(configured types.String, diags *diag.Diagnostics) (string, *sdkproject.Project, bool) {
	projectID, err := common.ResolveProjectID(r.clients, configured)
	if err != nil {
		diags.AddError("Missing project_id", err.Error())
		return "", nil, false
	}
	client, err := projectSettingsClient(r.clients, environmentResourceName, projectID, environmentScopes...)
	if err != nil {
		diags.AddError("Unsupported Appwrite credential", err.Error())
		return "", nil, false
	}
	return projectID, client, true
}

func (r *environmentResource) formatError(err error) string {
	formatted := common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(environmentResourceName, environmentScopes...))
	switch common.ErrorType(err) {
	case "project_environment_already_exists":
		return formatted + "\n\nThe project already has an environment with this ID. To manage it with " +
			"Terraform, import it with terraform import."
	case "project_environment_nested":
		return formatted + "\n\nproject_id names an environment. Environments belong to a regular project; " +
			"use that project's ID."
	case "general_route_not_found":
		return formatted + "\n\nProject environments are available on Appwrite Cloud only."
	}
	return formatted
}

func mapEnvironmentToState(e *models.Environment, model *environmentResourceModel) {
	model.ID = types.StringValue(e.Id)
	model.Name = types.StringValue(e.Name)
	model.CreatedAt = types.StringValue(e.CreatedAt)
	model.UpdatedAt = types.StringValue(e.UpdatedAt)
}
