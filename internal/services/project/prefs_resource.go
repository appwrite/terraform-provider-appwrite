package project

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	sdkproject "github.com/appwrite/sdk-for-go/v7/project"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

const prefsResourceName = "appwrite_project_prefs"

var prefsScopes = []string{scopeProjectRead, scopeProjectWrite}

// emptyProjectPrefs is how a project with no preferences reads back.
const emptyProjectPrefs = "{}"

var (
	_ resource.Resource                = &prefsResource{}
	_ resource.ResourceWithConfigure   = &prefsResource{}
	_ resource.ResourceWithImportState = &prefsResource{}
)

type prefsResource struct {
	clients *common.AppwriteClients
}

type prefsResourceModel struct {
	ID        types.String `tfsdk:"id"`
	ProjectID types.String `tfsdk:"project_id"`
	Prefs     types.String `tfsdk:"prefs"`
}

func NewPrefsResource() resource.Resource {
	return &prefsResource{}
}

func (r *prefsResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_prefs"
}

func (r *prefsResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a project's preferences: a free-form JSON object Appwrite stores for the project " +
			"and returns as stored. Every project has one, empty at first, so creating this resource replaces it " +
			"rather than creating anything, and destroying it empties it. Use one per project: two would " +
			"overwrite each other. Requires Appwrite 2.7.0 or later.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   projectIDDescription,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": common.ProjectIDAttribute(),
			"prefs": schema.StringAttribute{
				Description: "The preferences, as a JSON-encoded object, replacing any the project has. Use " +
					"jsonencode to write it and jsondecode to read it. Keys are compared in any order and 1.0 " +
					"equals 1, as Appwrite stores them. Appwrite stores at most 64 kB of JSON. `\"{}\"` removes every preference.",
				Required:   true,
				Validators: []validator.String{projectPrefsValidator{}},
			},
		},
	}
}

func (r *prefsResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *prefsResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan prefsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(&plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *prefsResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan prefsResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(&plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// apply replaces the project's preferences with the planned ones.
func (r *prefsResource) apply(plan *prefsResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	projectID, client, ok := r.client(plan.ProjectID, &diags)
	if !ok {
		return diags
	}
	body, err := projectPrefsBody(plan.Prefs.ValueString())
	if err != nil {
		diags.AddError("Invalid project preferences", err.Error())
		return diags
	}
	updated, err := client.UpdatePrefs(body)
	if err != nil {
		diags.AddError("Error updating project preferences", r.formatError(err))
		return diags
	}
	raw, err := rawProjectPrefs(updated.Decode)
	if err != nil {
		diags.AddError("Error reading project preferences", err.Error())
		return diags
	}
	plan.ID = types.StringValue(projectID)
	plan.ProjectID = types.StringValue(projectID)
	plan.Prefs, err = projectPrefsForState(plan.Prefs, raw)
	if err != nil {
		diags.AddError("Error reading project preferences", err.Error())
	}
	return diags
}

func (r *prefsResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state prefsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	current, err := client.GetPrefs()
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading project preferences", r.formatError(err))
		return
	}
	raw, err := rawProjectPrefs(current.Decode)
	if err != nil {
		resp.Diagnostics.AddError("Error reading project preferences", err.Error())
		return
	}

	state.ID = types.StringValue(projectID)
	state.ProjectID = types.StringValue(projectID)
	state.Prefs, err = projectPrefsForState(state.Prefs, raw)
	if err != nil {
		resp.Diagnostics.AddError("Error reading project preferences", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete empties the preferences, which is what a new project has.
func (r *prefsResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state prefsResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}
	body, _ := projectPrefsBody(emptyProjectPrefs)
	if _, err := client.UpdatePrefs(body); err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error removing project preferences", r.formatError(err))
	}
}

func (r *prefsResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProjectSettings(ctx, req, resp)
}

func (r *prefsResource) client(configured types.String, diags *diag.Diagnostics) (string, *sdkproject.Project, bool) {
	projectID, err := common.ResolveProjectID(r.clients, configured)
	if err != nil {
		diags.AddError("Missing project_id", err.Error())
		return "", nil, false
	}
	client, err := projectSettingsClient(r.clients, prefsResourceName, projectID, prefsScopes...)
	if err != nil {
		diags.AddError("Unsupported Appwrite credential", err.Error())
		return "", nil, false
	}
	return projectID, client, true
}

func (r *prefsResource) formatError(err error) string {
	formatted := common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(prefsResourceName, prefsScopes...))
	if common.ErrorType(err) == errorRouteNotFound {
		return formatted + "\n\nThis Appwrite has no route for project preferences, which Appwrite 2.7.0 added."
	}
	return formatted
}

// projectPrefsBody is what the route is sent for a JSON object.
//
// An empty object is sent as an empty array. Appwrite decodes a request body
// containing {} into an object rather than an array, so the route's
// associative-array validator rejects it, while [] reaches it as the empty
// array PHP uses for both. Numbers keep their digits.
func projectPrefsBody(raw string) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.UseNumber()
	var prefs map[string]any
	if err := decoder.Decode(&prefs); err != nil {
		return nil, err
	}
	if len(prefs) == 0 {
		return []any{}, nil
	}
	return prefs, nil
}

// rawProjectPrefs reads the preferences object out of a response. The SDK
// models it as a struct without fields, so it has to be decoded raw.
func rawProjectPrefs(decode func(any) error) (string, error) {
	var body json.RawMessage
	if err := decode(&body); err != nil {
		return "", fmt.Errorf("decoding preferences: %w", err)
	}
	// Appwrite answers {} for empty preferences, but PHP encodes an empty
	// array as [] wherever that substitution is not made.
	trimmed := string(bytes.TrimSpace(body))
	if trimmed == "" || trimmed == "null" || trimmed == "[]" {
		return emptyProjectPrefs, nil
	}
	return trimmed, nil
}

// projectPrefsForState chooses what to store for the preferences the server
// returned: the prior value when it holds the same preferences, so the
// configuration's spelling is not reported as a change, and the canonical
// form of anything else.
func projectPrefsForState(prior types.String, actual string) (types.String, error) {
	canonical, err := common.CanonicalPrefs(actual)
	if err != nil {
		return types.StringNull(), fmt.Errorf("decoding preferences: %w", err)
	}
	if !prior.IsNull() && !prior.IsUnknown() && common.PrefsEqual(prior.ValueString(), canonical) {
		return prior, nil
	}
	return types.StringValue(canonical), nil
}

// projectPrefsValidator rejects prefs that are not a JSON object at plan
// time. The 64 kB limit is left to the server, which measures it in PHP's
// encoding.
type projectPrefsValidator struct{}

func (projectPrefsValidator) Description(context.Context) string {
	return "value must be a JSON object"
}

func (v projectPrefsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (projectPrefsValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := common.CanonicalPrefs(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid project preferences",
			fmt.Sprintf("prefs must be a JSON object, such as the output of jsonencode({...}), but %s.", err))
	}
}
