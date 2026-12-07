package user

import (
	"context"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/users"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
)

var (
	_ resource.Resource                   = &userResource{}
	_ resource.ResourceWithConfigure      = &userResource{}
	_ resource.ResourceWithImportState    = &userResource{}
	_ resource.ResourceWithValidateConfig = &userResource{}
	_ resource.ResourceWithModifyPlan     = &userResource{}
)

type userResource struct {
	clients *common.AppwriteClients
}

type userResourceModel struct {
	ID                types.String `tfsdk:"id"`
	Name              types.String `tfsdk:"name"`
	Email             types.String `tfsdk:"email"`
	Phone             types.String `tfsdk:"phone"`
	Password          types.String `tfsdk:"password"`
	PasswordWO        types.String `tfsdk:"password_wo"`
	PasswordWOVersion types.Int64  `tfsdk:"password_wo_version"`
	PasswordHash      types.Object `tfsdk:"password_hash"`
	Prefs             types.String `tfsdk:"prefs"`
	MFA               types.Bool   `tfsdk:"mfa"`
	Status            types.Bool   `tfsdk:"status"`
	Labels            types.List   `tfsdk:"labels"`
	EmailVerification types.Bool   `tfsdk:"email_verification"`
	PhoneVerification types.Bool   `tfsdk:"phone_verification"`
	CreatedAt         types.String `tfsdk:"created_at"`
	UpdatedAt         types.String `tfsdk:"updated_at"`
	ProjectID         types.String `tfsdk:"project_id"`
}

func NewUserResource() resource.Resource {
	return &userResource{}
}

func (r *userResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_auth_user"
}

func (r *userResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an Appwrite user.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The user ID. Changing this forces a new resource to be created.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Description: "The user name.",
				Optional:    true,
			},
			"email": schema.StringAttribute{
				Description: "The user email address.",
				Optional:    true,
			},
			"phone": schema.StringAttribute{
				Description: "The user phone number in E.164 format.",
				Optional:    true,
			},
			"password": schema.StringAttribute{
				Description: "The user password. Not returned by the API, but stored in Terraform state. " +
					"Prefer password_wo, which is never written to state at all.",
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.ConflictsWith(path.MatchRoot("password_wo"))},
			},
			"password_wo": schema.StringAttribute{
				Description: "The user password, as a write-only argument. Terraform reads it from the " +
					"configuration during apply and never persists it. Change password_wo_version to apply a " +
					"new password, since Terraform cannot detect a change in a value it does not store. " +
					"Requires Terraform 1.11 or later.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				// The version is what makes a changed secret visible to
				// Terraform. Without it, switching an existing resource from
				// the stored attribute to this one leaves both versions null,
				// nothing compares unequal, and the apply reports success while
				// the old secret stays in place.
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("password_wo_version")),
				},
			},
			"password_wo_version": schema.Int64Attribute{
				Description: "Increment to apply a changed password_wo.",
				Optional:    true,
			},
			"password_hash": passwordHashAttribute(),
			"prefs": schema.StringAttribute{
				Description: "The user's preferences, as a JSON-encoded object. Use jsonencode to write it and " +
					"jsondecode to read it. When omitted, Terraform leaves the preferences as they are and " +
					"reports what the server holds, including what the user sets from a client. Setting it " +
					"replaces the whole object. Appwrite does not accept an empty object, so preferences cannot " +
					"be cleared once set: \"{}\" is rejected at plan time for a user that has preferences.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
				Validators:    []validator.String{common.PrefsValidator{Subject: "user"}},
			},
			"mfa": schema.BoolAttribute{
				Description: "Whether the user must pass a second factor, such as an authenticator app or a " +
					"verified email or phone, when signing in. When omitted, Terraform leaves it as it is and " +
					"reports what the server holds, including a change the user makes from a client.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.Bool{boolplanmodifier.UseStateForUnknown()},
			},
			"status": schema.BoolAttribute{
				Description: "Whether the user account is enabled. Defaults to true.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"labels": schema.ListAttribute{
				Description: "User labels.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
			},
			"email_verification": schema.BoolAttribute{
				Description: "Whether the user email is verified.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"phone_verification": schema.BoolAttribute{
				Description: "Whether the user phone is verified.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
			},
			"created_at": schema.StringAttribute{
				Description: "The user creation timestamp in ISO 8601 format.",
				Computed:    true,
			},
			"updated_at": schema.StringAttribute{
				Description: "The user last update timestamp in ISO 8601 format.",
				Computed:    true,
				PlanModifiers: []planmodifier.String{
					common.UseStateForUnknownUnlessUpdating(),
				},
			},
			"project_id": common.ProjectIDAttribute(),
		},
	}
}

// ValidateConfig checks password_hash against its algorithm at plan time.
func (r *userResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var hash types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root(passwordHashArgument), &hash)...)
	if resp.Diagnostics.HasError() || hash.IsNull() || hash.IsUnknown() {
		return
	}
	var model passwordHashModel
	resp.Diagnostics.Append(hash.As(ctx, &model, basetypes.ObjectAsOptions{})...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(validatePasswordHash(model)...)
}

// ModifyPlan refuses, at plan time, to clear preferences that are already set.
// Appwrite rejects an empty prefs object, so the apply would otherwise fail
// part-way, after any other change in the same plan had been made.
func (r *userResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var planned, current types.String
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("prefs"), &planned)...)
	resp.Diagnostics.Append(req.State.GetAttribute(ctx, path.Root("prefs"), &current)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if planned.IsNull() || planned.IsUnknown() || current.IsNull() || current.IsUnknown() {
		return
	}
	if common.PrefsEqual(planned.ValueString(), common.EmptyPrefs) && !common.PrefsEqual(current.ValueString(), common.EmptyPrefs) {
		resp.Diagnostics.AddAttributeError(path.Root("prefs"), "User preferences cannot be cleared",
			"Appwrite does not accept an empty preferences object, so preferences cannot be removed once set. "+
				"Set the keys you want to keep, or remove prefs from the configuration to stop managing them.")
	}
}

func (r *userResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *userResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan userResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, plan.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	usersClient := appwrite.NewUsers(r.clients.ClientForProject(projectID))

	var opts []users.CreateOption
	if !plan.Email.IsNull() {
		opts = append(opts, usersClient.WithCreateEmail(plan.Email.ValueString()))
	}
	if !plan.Phone.IsNull() {
		opts = append(opts, usersClient.WithCreatePhone(plan.Phone.ValueString()))
	}
	// A write-only argument never reaches the plan, so it has to be read from
	// the configuration.
	var passwordWO types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWO)...)
	if resp.Diagnostics.HasError() {
		return
	}
	switch {
	case !passwordWO.IsNull():
		opts = append(opts, usersClient.WithCreatePassword(passwordWO.ValueString()))
	case !plan.Password.IsNull():
		opts = append(opts, usersClient.WithCreatePassword(plan.Password.ValueString()))
	}
	if !plan.Name.IsNull() {
		opts = append(opts, usersClient.WithCreateName(plan.Name.ValueString()))
	}

	userID := plan.ID.ValueString()
	if plan.ID.IsNull() || plan.ID.IsUnknown() {
		userID = id.Unique()
	}

	var user *models.User
	if plan.PasswordHash.IsNull() || plan.PasswordHash.IsUnknown() {
		user, err = usersClient.Create(userID, opts...)
	} else {
		var hash passwordHashModel
		resp.Diagnostics.Append(plan.PasswordHash.As(ctx, &hash, basetypes.ObjectAsOptions{})...)
		if resp.Diagnostics.HasError() {
			return
		}
		user, err = createUserFromHash(usersClient, userID, plan.Email.ValueString(), plan.Name.ValueString(), hash)
	}
	if err != nil {
		resp.Diagnostics.AddError("Error creating user", common.FormatError(err))
		return
	}

	userID = user.Id

	// The routes that create a user from a password hash take no phone
	// number, so it is set once the user exists.
	if !plan.PasswordHash.IsNull() && !plan.Phone.IsNull() {
		_, err = usersClient.UpdatePhone(userID, plan.Phone.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error setting user phone", common.FormatError(err))
			return
		}
	}
	// A new user has MFA off and no preferences, so only a configuration
	// asking for something else needs a request.
	if !plan.MFA.IsNull() && !plan.MFA.IsUnknown() && plan.MFA.ValueBool() {
		_, err = usersClient.UpdateMFA(userID, true)
		if err != nil {
			resp.Diagnostics.AddError("Error enabling user MFA", common.FormatError(err))
			return
		}
	}
	if !plan.Prefs.IsNull() && !plan.Prefs.IsUnknown() && !common.PrefsEqual(plan.Prefs.ValueString(), common.EmptyPrefs) {
		if err = updatePrefs(usersClient, userID, plan.Prefs.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error setting user preferences", common.FormatError(err))
			return
		}
	}

	if !plan.Status.IsNull() && !plan.Status.IsUnknown() && !plan.Status.ValueBool() {
		_, err = usersClient.UpdateStatus(userID, false)
		if err != nil {
			resp.Diagnostics.AddError("Error setting user status", common.FormatError(err))
			return
		}
	}
	if !plan.Labels.IsNull() && !plan.Labels.IsUnknown() {
		var labels []string
		resp.Diagnostics.Append(plan.Labels.ElementsAs(ctx, &labels, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		_, err = usersClient.UpdateLabels(userID, labels)
		if err != nil {
			resp.Diagnostics.AddError("Error setting user labels", common.FormatError(err))
			return
		}
	}
	if !plan.EmailVerification.IsNull() && !plan.EmailVerification.IsUnknown() && plan.EmailVerification.ValueBool() {
		_, err = usersClient.UpdateEmailVerification(userID, true)
		if err != nil {
			resp.Diagnostics.AddError("Error setting email verification", common.FormatError(err))
			return
		}
	}
	if !plan.PhoneVerification.IsNull() && !plan.PhoneVerification.IsUnknown() && plan.PhoneVerification.ValueBool() {
		_, err = usersClient.UpdatePhoneVerification(userID, true)
		if err != nil {
			resp.Diagnostics.AddError("Error setting phone verification", common.FormatError(err))
			return
		}
	}

	// Read final state after all updates
	user, err = usersClient.Get(userID)
	if err != nil {
		resp.Diagnostics.AddError("Error reading user after create", common.FormatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	r.mapToState(ctx, user, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state userResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, state.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	usersClient := appwrite.NewUsers(r.clients.ClientForProject(projectID))

	user, err := usersClient.Get(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading user", common.FormatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	r.mapToState(ctx, user, &state, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *userResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan userResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var current userResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &current)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, plan.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	usersClient := appwrite.NewUsers(r.clients.ClientForProject(projectID))

	id := plan.ID.ValueString()
	var user *models.User

	if !plan.Name.IsNull() && plan.Name != current.Name {
		user, err = usersClient.UpdateName(id, plan.Name.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating user name", common.FormatError(err))
			return
		}
	}
	if !plan.Email.IsNull() && plan.Email != current.Email {
		user, err = usersClient.UpdateEmail(id, plan.Email.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating user email", common.FormatError(err))
			return
		}
	}
	if !plan.Phone.IsNull() && plan.Phone != current.Phone {
		user, err = usersClient.UpdatePhone(id, plan.Phone.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error updating user phone", common.FormatError(err))
			return
		}
	}
	// password_wo is absent from both plan and state, so nothing about it can
	// be compared. password_wo_version is the declared signal that it changed.
	var passwordWO types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("password_wo"), &passwordWO)...)
	if resp.Diagnostics.HasError() {
		return
	}
	updatePassword := !plan.Password.IsNull() && plan.Password != current.Password
	if !passwordWO.IsNull() && plan.PasswordWOVersion != current.PasswordWOVersion {
		updatePassword = true
	}
	if updatePassword {
		password := plan.Password.ValueString()
		if !passwordWO.IsNull() {
			password = passwordWO.ValueString()
		}
		user, err = usersClient.UpdatePassword(id, password)
		if err != nil {
			resp.Diagnostics.AddError("Error updating user password", common.FormatError(err))
			return
		}
	}
	if !plan.Status.IsNull() && plan.Status != current.Status {
		user, err = usersClient.UpdateStatus(id, plan.Status.ValueBool())
		if err != nil {
			resp.Diagnostics.AddError("Error updating user status", common.FormatError(err))
			return
		}
	}
	// labels is computed as well as optional, so an update that leaves it out
	// of the config plans it as unknown rather than null. ElementsAs cannot
	// represent an unknown value in a []string and fails the apply.
	if !plan.Labels.IsNull() && !plan.Labels.IsUnknown() {
		var labels []string
		resp.Diagnostics.Append(plan.Labels.ElementsAs(ctx, &labels, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		user, err = usersClient.UpdateLabels(id, labels)
		if err != nil {
			resp.Diagnostics.AddError("Error updating user labels", common.FormatError(err))
			return
		}
	}
	if !plan.EmailVerification.IsNull() && plan.EmailVerification != current.EmailVerification {
		user, err = usersClient.UpdateEmailVerification(id, plan.EmailVerification.ValueBool())
		if err != nil {
			resp.Diagnostics.AddError("Error updating email verification", common.FormatError(err))
			return
		}
	}
	if !plan.PhoneVerification.IsNull() && plan.PhoneVerification != current.PhoneVerification {
		user, err = usersClient.UpdatePhoneVerification(id, plan.PhoneVerification.ValueBool())
		if err != nil {
			resp.Diagnostics.AddError("Error updating phone verification", common.FormatError(err))
			return
		}
	}
	if !plan.MFA.IsNull() && !plan.MFA.IsUnknown() && plan.MFA != current.MFA {
		user, err = usersClient.UpdateMFA(id, plan.MFA.ValueBool())
		if err != nil {
			resp.Diagnostics.AddError("Error updating user MFA", common.FormatError(err))
			return
		}
	}
	// Preferences are written only when they differ from what the server
	// holds. An omitted prefs plans as the prior value, which is what keeps a
	// configuration that never mentions them from touching them.
	if !plan.Prefs.IsNull() && !plan.Prefs.IsUnknown() && !common.PrefsEqual(plan.Prefs.ValueString(), current.Prefs.ValueString()) {
		if err = updatePrefs(usersClient, id, plan.Prefs.ValueString()); err != nil {
			resp.Diagnostics.AddError("Error updating user preferences", common.FormatError(err))
			return
		}
		// The prefs route answers with the preferences alone, so the user is
		// read back for its new update timestamp.
		user = nil
	}
	// password_hash is used only on create, so a change that reaches here is
	// one the plan let through without replacing the user: removing it, or
	// first setting it on an imported user. Either is only recorded. After
	// that the next change replaces the user like any other.
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, nil)...)

	if user == nil {
		user, err = usersClient.Get(id)
		if err != nil {
			resp.Diagnostics.AddError("Error reading user", common.FormatError(err))
			return
		}
	}

	plan.ProjectID = types.StringValue(projectID)
	r.mapToState(ctx, user, &plan, &resp.Diagnostics)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *userResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state userResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, state.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	usersClient := appwrite.NewUsers(r.clients.ClientForProject(projectID))

	_, err = usersClient.Delete(state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting user", common.FormatError(err))
	}
}

func (r *userResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
	resp.Diagnostics.Append(resp.Private.SetKey(ctx, importedKey, []byte("true"))...)
}

// updatePrefs replaces a user's preferences.
func updatePrefs(client *users.Users, userID, prefs string) error {
	object, err := common.DecodeJSONObject(prefs)
	if err != nil {
		return fmt.Errorf("decoding prefs: %w", err)
	}
	_, err = client.UpdatePrefs(userID, object)
	return err
}

func (r *userResource) mapToState(ctx context.Context, user *models.User, model *userResourceModel, diagnostics *diag.Diagnostics) {
	model.ID = types.StringValue(user.Id)
	model.CreatedAt = types.StringValue(user.CreatedAt)
	model.UpdatedAt = types.StringValue(user.UpdatedAt)
	model.Status = types.BoolValue(user.Status)
	model.EmailVerification = types.BoolValue(user.EmailVerification)
	model.PhoneVerification = types.BoolValue(user.PhoneVerification)
	model.MFA = types.BoolValue(user.Mfa)

	// Preferences already in the model are kept when they hold the same
	// object, so the configured spelling survives a refresh.
	raw, err := common.RawPrefs(user.Decode)
	if err == nil {
		model.Prefs, err = common.PrefsForState(model.Prefs, raw)
	}
	if err != nil {
		diagnostics.AddError("Error reading user preferences", err.Error())
	}

	if user.Name != "" {
		model.Name = types.StringValue(user.Name)
	}
	if user.Email != "" {
		model.Email = types.StringValue(user.Email)
	}
	if user.Phone != "" {
		model.Phone = types.StringValue(user.Phone)
	}

	labelsList, diags := types.ListValueFrom(ctx, types.StringType, user.Labels)
	diagnostics.Append(diags...)
	model.Labels = labelsList
}
