package organization

import (
	"context"
	"fmt"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	sdkorganization "github.com/appwrite/sdk-for-go/v7/organization"
	"github.com/appwrite/sdk-for-go/v7/query"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const membershipResourceName = "appwrite_organization_membership"

var membershipScopes = []string{"organization.memberships.read", "organization.memberships.write"}

var (
	_ resource.Resource                     = &membershipResource{}
	_ resource.ResourceWithConfigure        = &membershipResource{}
	_ resource.ResourceWithImportState      = &membershipResource{}
	_ resource.ResourceWithConfigValidators = &membershipResource{}
)

type membershipResource struct {
	clients *common.AppwriteClients
}

type membershipResourceModel struct {
	ID             types.String `tfsdk:"id"`
	UserID         types.String `tfsdk:"user_id"`
	Email          types.String `tfsdk:"email"`
	Name           types.String `tfsdk:"name"`
	Roles          types.Set    `tfsdk:"roles"`
	Confirm        types.Bool   `tfsdk:"confirm"`
	JoinedAt       types.String `tfsdk:"joined_at"`
	UserName       types.String `tfsdk:"user_name"`
	UserEmail      types.String `tfsdk:"user_email"`
	CreatedAt      types.String `tfsdk:"created_at"`
	UpdatedAt      types.String `tfsdk:"updated_at"`
	OrganizationID types.String `tfsdk:"organization_id"`
}

func NewMembershipResource() resource.Resource {
	return &membershipResource{}
}

func (r *membershipResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organization_membership"
}

func (r *membershipResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	adoptable := []planmodifier.String{requiresReplaceUnlessAdopting()}
	unchanging := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}

	resp.Schema = schema.Schema{
		Description: "Manages a member of an Appwrite Cloud organization. Because the provider authenticates with " +
			"an organization API key, Appwrite adds the member straight away: the membership is confirmed and no " +
			"invitation email is sent. Identify the member by exactly one of user_id or email. Given an email " +
			"address that belongs to no Appwrite account, Appwrite creates one; destroying the membership does not " +
			"delete that account.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The membership ID, assigned by Appwrite.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"user_id": schema.StringAttribute{
				Description: "The ID of an existing Appwrite account to add to the organization. When the member " +
					"is given by email instead, this is the ID of the account Appwrite matched or created. " +
					common.ForcesReplacementNote,
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplace(),
				},
			},
			"email": schema.StringAttribute{
				Description: "The email address of the member. Appwrite adds the account with this address, or " +
					"creates one if there is none. Appwrite matches it in lowercase. Not read back: a later change to " +
					"the account's address shows in user_email, not here. " + common.ForcesReplacementNote,
				Optional:      true,
				PlanModifiers: adoptable,
			},
			"name": schema.StringAttribute{
				Description: "The name to give the account Appwrite creates when email matches none. Ignored when " +
					"the account already exists. Defaults to the email address. " + common.ForcesReplacementNote,
				Optional:      true,
				PlanModifiers: adoptable,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(128),
					stringvalidator.ConflictsWith(path.MatchRoot("user_id")),
				},
			},
			"roles": schema.SetAttribute{
				Description: "The member's roles in the organization, such as owner, developer, editor, analyst " +
					"or billing. Granting owner needs an organization API key an owner created. Order does not " +
					"matter. Updated in place.",
				Required:    true,
				ElementType: types.StringType,
				Validators:  roleValidators(),
			},
			"confirm": schema.BoolAttribute{
				Description: "Whether the member has joined the organization. Always true for a membership created " +
					"by this resource; an imported membership may still be a pending invitation, which the member " +
					"accepts from the email Appwrite sent them.",
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"joined_at": schema.StringAttribute{
				Description:   "When the member joined the organization, in ISO 8601 format. Empty for a pending invitation.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"user_name": schema.StringAttribute{
				Description:   "The member's current name.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"user_email": schema.StringAttribute{
				Description:   "The member's current email address.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"created_at": schema.StringAttribute{
				Description:   "The membership creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"updated_at": schema.StringAttribute{
				Description: "The membership last update timestamp in ISO 8601 format.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					common.UseStateForUnknownUnlessUpdating(),
				},
			},
			"organization_id": common.OrganizationIDAttribute(),
		},
	}
}

func (r *membershipResource) ConfigValidators(context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(
			path.MatchRoot("user_id"),
			path.MatchRoot("email"),
		),
	}
}

func (r *membershipResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *membershipResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan membershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(plan.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	var roles []string
	resp.Diagnostics.Append(plan.Roles.ElementsAs(ctx, &roles, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	membership, err := createMembership(client, plan, roles)
	if err != nil && membership == nil {
		resp.Diagnostics.AddError("Error creating organization membership",
			common.FormatErrorWithAuthGuidance(err, guidance())+alreadyMemberHint(client, plan, organizationID, err))
		return
	}

	plan.OrganizationID = types.StringValue(organizationID)
	resp.Diagnostics.Append(mapMembershipToState(ctx, membership, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err != nil {
		// The membership exists but holds the invitation's roles. Keep it in
		// state so that it is not left unmanaged; Terraform marks it tainted
		// and replaces it on the next apply.
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		resp.Diagnostics.AddError("Error setting organization membership roles",
			"Appwrite confirmed a pending invitation for this account, but setting its roles failed: "+
				common.FormatErrorWithAuthGuidance(err, guidance())+
				"\n\nThe membership is saved with the invitation's roles and will be replaced on the next apply.")
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *membershipResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state membershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(state.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	// A membership of another organization reads as not found too, so every
	// 404 means the member has left this one.
	membership, err := client.GetMembership(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading organization membership", common.FormatErrorWithAuthGuidance(err, guidance()))
		return
	}

	state.OrganizationID = types.StringValue(organizationID)
	resp.Diagnostics.Append(mapMembershipToState(ctx, membership, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *membershipResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, current membershipResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &current)...)
	if resp.Diagnostics.HasError() {
		return
	}
	organizationID, client, ok := r.client(plan.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	membershipID := plan.ID.ValueString()
	membership, err := client.GetMembership(membershipID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading organization membership", common.FormatErrorWithAuthGuidance(err, guidance()))
		return
	}

	// Setting email on an imported membership adopts it rather than
	// replacing it, so the address has to be the member's.
	if msg := adoptionMismatch(plan, current, membership); msg != "" {
		resp.Diagnostics.AddError("Configuration does not match the imported membership", msg)
		return
	}

	if !plan.Roles.Equal(current.Roles) {
		var roles []string
		resp.Diagnostics.Append(plan.Roles.ElementsAs(ctx, &roles, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		membership, err = client.UpdateMembership(membershipID, nonNilRoles(roles))
		if err != nil {
			resp.Diagnostics.AddError("Error updating organization membership roles", common.FormatErrorWithAuthGuidance(err, guidance()))
			return
		}
	}

	// Whatever was being adopted now is, so the next change to these
	// arguments replaces the membership like any other.
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)

	plan.OrganizationID = types.StringValue(organizationID)
	resp.Diagnostics.Append(mapMembershipToState(ctx, membership, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *membershipResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state membershipResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.OrganizationID, &resp.Diagnostics)
	if !ok {
		return
	}

	_, err := client.DeleteMembership(state.ID.ValueString())
	if err == nil || common.IsNotFoundError(err) {
		return
	}
	detail := common.FormatErrorWithAuthGuidance(err, guidance())
	if common.ErrorType(err) == "membership_deletion_prohibited" {
		detail += "\n\nAppwrite keeps the organization's last owner, and the member whose payment method the " +
			"organization bills. Add another owner, or change the payment method, before removing this member."
	}
	resp.Diagnostics.AddError("Error deleting organization membership", detail)
}

func (r *membershipResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	const expected = "membership_id or organization_id/membership_id"

	parts := strings.Split(req.ID, "/")
	for _, part := range parts {
		if part == "" {
			resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected %s, got: %s", expected, req.ID))
			return
		}
	}
	switch len(parts) {
	case 1:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[0])...)
	case 2:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("organization_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	default:
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected %s, got: %s", expected, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("true"))...)
}

func (r *membershipResource) client(organizationID types.String, diags *diag.Diagnostics) (string, *sdkorganization.Organization, bool) {
	resolved, err := common.ResolveOrganizationID(r.clients, organizationID)
	if err != nil {
		diags.AddError("Error resolving organization ID", err.Error())
		return "", nil, false
	}
	if err := common.ValidateOrganizationCredential(r.clients, membershipResourceName, membershipScopes...); err != nil {
		diags.AddError("Invalid credential", err.Error())
		return "", nil, false
	}
	return resolved, appwrite.NewOrganization(r.clients.ClientForOrganization(resolved)), true
}

func guidance() string {
	return common.OrganizationCredentialGuidance(membershipResourceName, membershipScopes...)
}

// createMembership adds the member the plan identifies to the organization.
//
// Exactly one of user_id and email is set; the config validators guarantee
// it. url is never sent: Appwrite uses it only for the link in the invitation
// email, and with an API key it sends no invitation.
func createMembership(client *sdkorganization.Organization, plan membershipResourceModel, roles []string) (*models.Membership, error) {
	var opts []sdkorganization.CreateMembershipOption
	if v := plan.UserID; !v.IsNull() && !v.IsUnknown() {
		opts = append(opts, client.WithCreateMembershipUserId(v.ValueString()))
	}
	if v := plan.Email; !v.IsNull() && !v.IsUnknown() {
		opts = append(opts, client.WithCreateMembershipEmail(v.ValueString()))
	}
	if v := plan.Name; !v.IsNull() && !v.IsUnknown() {
		opts = append(opts, client.WithCreateMembershipName(v.ValueString()))
	}
	roles = nonNilRoles(roles)
	membership, err := client.CreateMembership(roles, opts...)
	if err != nil {
		return nil, err
	}
	// A pending invitation for the same account, such as one sent from the
	// Console, is confirmed and returned rather than refused, with the roles
	// it was sent with. Set the configured ones, or state would disagree with
	// the plan. If that fails the membership still exists, so it is returned
	// along with the error.
	if !sameRoles(membership.Roles, roles) {
		updated, err := client.UpdateMembership(membership.Id, roles)
		if err != nil {
			return membership, err
		}
		return updated, nil
	}
	return membership, nil
}

// nonNilRoles turns no roles into an empty list: nil would be encoded as
// null, which the server rejects.
func nonNilRoles(roles []string) []string {
	if roles == nil {
		return []string{}
	}
	return roles
}

// alreadyMemberHint explains a create refused because the account already
// belongs to the organization. It names the import ID when the existing
// membership can be found.
func alreadyMemberHint(client *sdkorganization.Organization, plan membershipResourceModel, organizationID string, err error) string {
	if common.ErrorType(err) != "membership_already_confirmed" {
		return ""
	}
	hint := "\n\nThe account is already a member of the organization. To manage that membership, import it with " +
		"the ID organization_id/membership_id."
	if plan.UserID.IsNull() || plan.UserID.IsUnknown() {
		return hint
	}
	list, listErr := client.ListMemberships(client.WithListMembershipsQueries([]string{
		query.Equal("userId", plan.UserID.ValueString()),
	}))
	if listErr != nil || len(list.Memberships) != 1 {
		return hint
	}
	return fmt.Sprintf("\n\nThe account is already a member of the organization. To manage that membership, "+
		"import it with the ID %s/%s.", organizationID, list.Memberships[0].Id)
}

// adoptionMismatch reports an email being adopted onto an imported membership
// that belongs to someone else. Appwrite stores addresses in lowercase, so
// they compare without case.
func adoptionMismatch(plan, current membershipResourceModel, membership *models.Membership) string {
	if current.Email.IsNull() && !plan.Email.IsNull() && !strings.EqualFold(plan.Email.ValueString(), membership.UserEmail) {
		return fmt.Sprintf("Membership %s belongs to account %s, whose email address is %q, not %q. "+
			"Correct email, or remove the membership from state and let Terraform create one for that address.",
			membership.Id, membership.UserId, membership.UserEmail, plan.Email.ValueString())
	}
	return ""
}

// mapMembershipToState copies what Appwrite reports about a membership into
// the model. email and name are what the membership was created from and are
// left as they are.
func mapMembershipToState(ctx context.Context, membership *models.Membership, model *membershipResourceModel) diag.Diagnostics {
	model.ID = types.StringValue(membership.Id)
	model.UserID = types.StringValue(membership.UserId)
	model.Confirm = types.BoolValue(membership.Confirm)
	model.JoinedAt = types.StringValue(membership.Joined)
	model.UserName = types.StringValue(membership.UserName)
	model.UserEmail = types.StringValue(membership.UserEmail)
	model.CreatedAt = types.StringValue(membership.CreatedAt)
	model.UpdatedAt = types.StringValue(membership.UpdatedAt)

	roles, diags := types.SetValueFrom(ctx, types.StringType, uniqueRoles(membership.Roles))
	model.Roles = roles
	return diags
}
