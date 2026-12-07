package app

import (
	"context"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/organization"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const organizationInstallationResourceName = "appwrite_organization_installation"

// organizationInstallationScopes are what the organization installation
// routes check.
var organizationInstallationScopes = []string{"organization.installations.read", "organization.installations.write"}

var (
	_ resource.Resource                = &organizationInstallationResource{}
	_ resource.ResourceWithConfigure   = &organizationInstallationResource{}
	_ resource.ResourceWithImportState = &organizationInstallationResource{}
)

type organizationInstallationResource struct {
	clients *common.AppwriteClients
}

type organizationInstallationResourceModel struct {
	ID                   types.String `tfsdk:"id"`
	AppID                types.String `tfsdk:"app_id"`
	AuthorizationDetails types.String `tfsdk:"authorization_details"`
	Scopes               types.Set    `tfsdk:"scopes"`
	CreatedAt            types.String `tfsdk:"created_at"`
	UpdatedAt            types.String `tfsdk:"updated_at"`
	OrganizationID       types.String `tfsdk:"organization_id"`
}

func (m *organizationInstallationResourceModel) fields() installationFields {
	return installationFields{
		ID: m.ID, AppID: m.AppID, AuthorizationDetails: m.AuthorizationDetails,
		Scopes: m.Scopes, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

func (m *organizationInstallationResourceModel) setFields(f installationFields) {
	m.ID, m.AppID, m.AuthorizationDetails = f.ID, f.AppID, f.AuthorizationDetails
	m.Scopes, m.CreatedAt, m.UpdatedAt = f.Scopes, f.CreatedAt, f.UpdatedAt
}

func NewOrganizationInstallationResource() resource.Resource {
	return &organizationInstallationResource{}
}

func (r *organizationInstallationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_installation"
}

func (r *organizationInstallationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	attributes := installationAttributes("organization")
	attributes["organization_id"] = common.OrganizationIDAttribute()

	resp.Schema = schema.Schema{
		Description: "Manages the installation of an app registered on the Appwrite Cloud console on an " +
			"organization, which lets the app act for the organization with the scopes it asks for.",
		Attributes: attributes,
	}
}

func (r *organizationInstallationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if clients := configure(req, resp); clients != nil {
		r.clients = clients
	}
}

func (r *organizationInstallationResource) client(organizationID types.String, diags *diag.Diagnostics) (string, *organization.Organization, bool) {
	resolved, err := common.ResolveOrganizationID(r.clients, organizationID)
	if err != nil {
		diags.AddError("Error resolving organization ID", err.Error())
		return "", nil, false
	}
	if err := common.ValidateOrganizationCredential(r.clients, organizationInstallationResourceName, organizationInstallationScopes...); err != nil {
		diags.AddError("Invalid credential", err.Error())
		return "", nil, false
	}
	return resolved, appwrite.NewOrganization(r.clients.ClientForOrganization(resolved)), true
}

func (r *organizationInstallationResource) formatError(err error) string {
	return common.FormatErrorWithAuthGuidance(err,
		common.OrganizationCredentialGuidance(organizationInstallationResourceName, organizationInstallationScopes...))
}

func (r *organizationInstallationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan organizationInstallationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(plan.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	var opts []organization.CreateInstallationOption
	if v := plan.AuthorizationDetails; !v.IsNull() && !v.IsUnknown() {
		opts = append(opts, client.WithCreateInstallationAuthorizationDetails(v.ValueString()))
	}
	installation, err := client.CreateInstallation(plan.AppID.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error installing app on organization", r.formatError(err)+installHint(err, organizationID+"/<installation_id>"))
		return
	}

	plan.OrganizationID = types.StringValue(organizationID)
	fields := plan.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	plan.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *organizationInstallationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state organizationInstallationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(state.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	installation, err := client.GetInstallation(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading organization installation", r.formatError(err))
		return
	}

	state.OrganizationID = types.StringValue(organizationID)
	fields := state.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	state.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update changes the authorization details, the one argument that does not
// force replacement. Appwrite also refreshes the granted scopes to what the
// app asks for now and revokes the installation's access tokens.
func (r *organizationInstallationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan organizationInstallationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(plan.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	installation, err := client.UpdateInstallation(plan.ID.ValueString(),
		client.WithUpdateInstallationAuthorizationDetails(detailsToSend(plan.AuthorizationDetails)))
	if err != nil {
		resp.Diagnostics.AddError("Error updating organization installation", r.formatError(err))
		return
	}

	plan.OrganizationID = types.StringValue(organizationID)
	fields := plan.fields()
	resp.Diagnostics.Append(mapInstallation(ctx, installation, &fields)...)
	plan.setFields(fields)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *organizationInstallationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state organizationInstallationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	// Uninstalling revokes every access token issued for the installation.
	_, err := client.DeleteInstallation(state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error uninstalling app from organization", r.formatError(err))
	}
}

func (r *organizationInstallationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importState(ctx, req, resp, "organization_id", "id")
}
