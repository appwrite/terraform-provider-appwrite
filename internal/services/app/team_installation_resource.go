package app

import (
	"context"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/teams"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const teamInstallationResourceName = "appwrite_auth_team_installation"

// teamScopes are what the team installation routes check.
var teamScopes = []string{"teams.read", "teams.write"}

var (
	_ resource.Resource                = &teamInstallationResource{}
	_ resource.ResourceWithConfigure   = &teamInstallationResource{}
	_ resource.ResourceWithImportState = &teamInstallationResource{}
)

type teamInstallationResource struct {
	clients *common.AppwriteClients
}

type teamInstallationResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	TeamID               types.String `tfsdk:"team_id"`
	AppID                types.String `tfsdk:"app_id"`
	AuthorizationDetails types.String `tfsdk:"authorization_details"`
	Scopes               types.Set    `tfsdk:"scopes"`
	CreatedAt            types.String `tfsdk:"created_at"`
	UpdatedAt            types.String `tfsdk:"updated_at"`
	ProjectID            types.String `tfsdk:"project_id"`
}

func (m *teamInstallationResourceModel) fields() installationFields {
	return installationFields{
		ID: m.ID, AppID: m.AppID, AuthorizationDetails: m.AuthorizationDetails,
		Scopes: m.Scopes, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func (m *teamInstallationResourceModel) setFields(f installationFields) {
	m.ID, m.AppID, m.AuthorizationDetails = f.ID, f.AppID, f.AuthorizationDetails
	m.Scopes, m.CreatedAt, m.UpdatedAt = f.Scopes, f.CreatedAt, f.UpdatedAt
}

func NewTeamInstallationResource() resource.Resource {
	return &teamInstallationResource{}
}

func (r *teamInstallationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_auth_team_installation"
}

func (r *teamInstallationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := installationAttributes("team")
	attributes["team_id"] = schema.StringAttribute{
		Description:   "The ID of the project team to install the app on. " + common.ForcesReplacementNote,
		Required:      true,
		PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
	}
	attributes["project_id"] = common.ProjectIDAttribute()

	resp.Schema = schema.Schema{
		Description: "Manages the installation of an Appwrite Cloud app on one of the same project's teams, " +
			"which lets the app act for the team with the scopes it asks for.",
		Attributes: attributes,
	}
}

func (r *teamInstallationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if clients := configure(req, resp); clients != nil {
		r.clients = clients
	}
}

func (r *teamInstallationResource) client(projectID types.String, diags *diag.Diagnostics) (string, *teams.Teams, bool) {
	resolved, err := common.ResolveProjectID(r.clients, projectID)
	if err != nil {
		diags.AddError("Error resolving project ID", err.Error())
		return "", nil, false
	}
	if err := common.ValidateProjectCredential(r.clients, teamInstallationResourceName, teamScopes...); err != nil {
		diags.AddError("Invalid credential", err.Error())
		return "", nil, false
	}
	return resolved, appwrite.NewTeams(r.clients.ClientForProject(resolved)), true
}

func (r *teamInstallationResource) formatError(err error) string {
	return common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(teamInstallationResourceName, teamScopes...))
}

func (r *teamInstallationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan teamInstallationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	var opts []teams.CreateInstallationOption
	if v := plan.AuthorizationDetails; !v.IsNull() && !v.IsUnknown() {
		opts = append(opts, client.WithCreateInstallationAuthorizationDetails(v.ValueString()))
	}
	teamID := plan.TeamID.ValueString()
	installation, err := client.CreateInstallation(teamID, plan.AppID.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error installing app on team", r.formatError(err)+installHint(err, teamID+"/<installation_id>"))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	plan.TeamID = types.StringValue(installation.TeamId)
	fields := plan.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	plan.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *teamInstallationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state teamInstallationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	// An installation goes with its team or its app, and Appwrite reports one
	// of another team as not found too, so every 404 means it is gone.
	installation, err := client.GetInstallation(state.TeamID.ValueString(), state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading team installation", r.formatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	state.TeamID = types.StringValue(installation.TeamId)
	fields := state.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	state.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update changes the authorization details, the one argument that does not
// force replacement. Appwrite also refreshes the granted scopes to what the
// app asks for now and revokes the installation's access tokens.
func (r *teamInstallationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan teamInstallationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	installation, err := client.UpdateInstallation(plan.TeamID.ValueString(), plan.ID.ValueString(),
		client.WithUpdateInstallationAuthorizationDetails(detailsToSend(plan.AuthorizationDetails)))
	if err != nil {
		resp.Diagnostics.AddError("Error updating team installation", r.formatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	fields := plan.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	plan.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *teamInstallationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state teamInstallationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	// Uninstalling revokes every access token issued for the installation.
	_, err := client.DeleteInstallation(state.TeamID.ValueString(), state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error uninstalling app from team", r.formatError(err))
	}
}

func (r *teamInstallationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importState(ctx, req, resp, "project_id", "team_id", "id")
}
