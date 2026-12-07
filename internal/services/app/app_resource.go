package app

import (
	"context"
	"fmt"
	"regexp"

	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	appResourceName = "appwrite_app"

	typePublic       = "public"
	typeConfidential = "confidential"

	maxNameLength        = 128
	maxDescriptionLength = 1024
	maxTaglineLength     = 256
	maxTagLength         = 64
	maxLabelLength       = 36
	// maxArrayItems is APP_LIMIT_ARRAY_PARAMS_SIZE, the most items Appwrite
	// accepts in contacts, tags, images and installation scopes.
	maxArrayItems = 100
	// maxLabels is APP_LIMIT_ARRAY_LABELS_SIZE.
	maxLabels = 1000

	// labelOfficial marks an app the server owns. Every route that manages an
	// app refuses one that carries it, the labels route included, so applying
	// it is one-way: the app could no longer be updated or destroyed.
	labelOfficial = "official"
	// labelOAuthDCR records that OAuth2 dynamic client registration created
	// the app. Only the server sets it, the labels route refuses it and keeps
	// it through every replacement, so it is not something to configure.
	labelOAuthDCR = "oauth-dcr"
)

var labelPattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)

var (
	_ resource.Resource                = &appResource{}
	_ resource.ResourceWithConfigure   = &appResource{}
	_ resource.ResourceWithImportState = &appResource{}
)

type appResource struct {
	clients *common.AppwriteClients
}

type appResourceModel struct {
	ID                      types.String `tfsdk:"id"`
	Name                    types.String `tfsdk:"name"`
	Type                    types.String `tfsdk:"type"`
	Enabled                 types.Bool   `tfsdk:"enabled"`
	RedirectURIs            types.List   `tfsdk:"redirect_uris"`
	PostLogoutRedirectURIs  types.List   `tfsdk:"post_logout_redirect_uris"`
	DeviceFlow              types.Bool   `tfsdk:"device_flow"`
	Description             types.String `tfsdk:"description"`
	Tagline                 types.String `tfsdk:"tagline"`
	ClientURI               types.String `tfsdk:"client_uri"`
	LogoURI                 types.String `tfsdk:"logo_uri"`
	PrivacyPolicyURL        types.String `tfsdk:"privacy_policy_url"`
	TermsURL                types.String `tfsdk:"terms_url"`
	SupportURL              types.String `tfsdk:"support_url"`
	DataDeletionURL         types.String `tfsdk:"data_deletion_url"`
	Contacts                types.List   `tfsdk:"contacts"`
	Tags                    types.List   `tfsdk:"tags"`
	Images                  types.List   `tfsdk:"images"`
	Labels                  types.Set    `tfsdk:"labels"`
	TeamID                  types.String `tfsdk:"team_id"`
	InstallationScopes      types.Set    `tfsdk:"installation_scopes"`
	InstallationRedirectURL types.String `tfsdk:"installation_redirect_url"`
	CreatedAt               types.String `tfsdk:"created_at"`
	UpdatedAt               types.String `tfsdk:"updated_at"`
	ProjectID               types.String `tfsdk:"project_id"`
}

func NewAppResource() resource.Resource {
	return &appResource{}
}

func (r *appResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_app"
}

func (r *appResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	emptyList := listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{}))
	emptySet := setdefault.StaticValue(types.SetValueMust(types.StringType, []attr.Value{}))
	emptyString := stringdefault.StaticString("")
	url := func(description string) schema.StringAttribute {
		return schema.StringAttribute{
			Description: description + " Defaults to empty.",
			Optional:    true,
			Computed:    true,
			Default:     emptyString,
		}
	}

	resp.Schema = schema.Schema{
		Description: "Manages an app on an Appwrite Cloud project: an OAuth2 client the project's users can " +
			"sign in to, and that teams can install.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The app ID, which is also its OAuth2 client ID. Generated when not set. " + common.ForcesReplacementNote,
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
				Validators:    idValidators(),
			},
			"name": schema.StringAttribute{
				Description: fmt.Sprintf("The app name, up to %d characters.", maxNameLength),
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthBetween(1, maxNameLength)},
			},
			"type": schema.StringAttribute{
				Description: "The OAuth2 client type: `confidential` for a server-side client that authenticates " +
					"with a client secret, or `public` for a single-page, mobile or native app that cannot keep " +
					"one and must use PKCE instead. An app with client secrets cannot become `public` until " +
					"they are deleted, and a `public` app cannot have any. Defaults to `confidential`.",
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(typeConfidential),
				Validators: []validator.String{stringvalidator.OneOf(typeConfidential, typePublic)},
			},
			"enabled": schema.BoolAttribute{
				Description: "Whether the app is enabled. A disabled app cannot be installed. Defaults to true.",
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
			},
			"redirect_uris": schema.ListAttribute{
				Description: "The URIs the app may redirect users to after they authorize it. Each must be an " +
					"https URL, an http loopback URL (localhost, 127.0.0.1 or [::1]), or a private-use scheme URI " +
					"such as `com.example.app:/oauth`, without a fragment.",
				Required:    true,
				ElementType: types.StringType,
			},
			"post_logout_redirect_uris": schema.ListAttribute{
				Description: "The URIs the OpenID Connect logout endpoint may redirect users to after ending " +
					"their session, under the same rules as redirect_uris. Defaults to none.",
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptyList,
			},
			"device_flow": schema.BoolAttribute{
				Description: "Whether the app may use the OAuth2 device authorization grant (RFC 8628), for " +
					"input-constrained devices such as TVs and command-line tools. Defaults to false.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
			},
			"description": schema.StringAttribute{
				Description: fmt.Sprintf("The description shown to users when they authorize the app, up to "+
					"%d characters. Defaults to empty.", maxDescriptionLength),
				Optional:   true,
				Computed:   true,
				Default:    emptyString,
				Validators: []validator.String{stringvalidator.LengthAtMost(maxDescriptionLength)},
			},
			"tagline": schema.StringAttribute{
				Description: fmt.Sprintf("The tagline shown to users when they authorize the app, up to %d "+
					"characters. Defaults to empty.", maxTaglineLength),
				Optional:   true,
				Computed:   true,
				Default:    emptyString,
				Validators: []validator.String{stringvalidator.LengthAtMost(maxTaglineLength)},
			},
			"client_uri":         url("The app's homepage URL, shown to users when they authorize it."),
			"logo_uri":           url("The app's logo URL, shown to users when they authorize it."),
			"privacy_policy_url": url("The app's privacy policy URL, shown to users when they authorize it."),
			"terms_url":          url("The app's terms of service URL, shown to users when they authorize it."),
			"support_url":        url("The app's support URL, shown to users when they authorize it."),
			"data_deletion_url":  url("The URL where users can ask for their data to be deleted, shown when they authorize the app."),
			"contacts": schema.ListAttribute{
				Description: fmt.Sprintf("Support or security contact email addresses, up to %d. Defaults to none.", maxArrayItems),
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptyList,
				Validators:  []validator.List{listvalidator.SizeAtMost(maxArrayItems)},
			},
			"tags": schema.ListAttribute{
				Description: fmt.Sprintf("Tags shown to users when they authorize the app, up to %d of up to %d "+
					"characters each. Defaults to none.", maxArrayItems, maxTagLength),
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptyList,
				Validators: []validator.List{
					listvalidator.SizeAtMost(maxArrayItems),
					listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, maxTagLength)),
				},
			},
			"images": schema.ListAttribute{
				Description: fmt.Sprintf("Image URLs, such as screenshots, shown to users when they authorize "+
					"the app, up to %d. Defaults to none.", maxArrayItems),
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptyList,
				Validators:  []validator.List{listvalidator.SizeAtMost(maxArrayItems)},
			},
			"labels": schema.SetAttribute{
				Description: fmt.Sprintf("Labels for the app, up to %d of up to %d letters and digits each. "+
					"Users cannot change them; only an API key can. `%s` is refused: Appwrite stops every "+
					"change to an app that carries it, including its deletion. The `%s` label Appwrite puts on "+
					"apps created by dynamic client registration is left out, since nothing but the server can "+
					"set or remove it. Defaults to none.", maxLabels, maxLabelLength, labelOfficial, labelOAuthDCR),
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptySet,
				Validators: []validator.Set{
					setvalidator.SizeAtMost(maxLabels),
					setvalidator.ValueStringsAre(
						stringvalidator.LengthBetween(1, maxLabelLength),
						stringvalidator.RegexMatches(labelPattern, "must contain only letters and digits"),
						stringvalidator.NoneOf(labelOfficial),
					),
				},
			},
			"team_id": schema.StringAttribute{
				Description: "The ID of the project team that owns the app. Changing it transfers the app to " +
					"that team in place. Appwrite cannot take an app away from its team, so removing this " +
					"argument leaves the owner as it is.",
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"installation_scopes": schema.SetAttribute{
				Description: fmt.Sprintf("The scopes the app asks for when a team installs it, up to %d. Only "+
					"scopes the project's OAuth2 server allows for installations are accepted. An installation "+
					"is granted the scopes the app asks for when it is created or updated; changing them here "+
					"does not change existing installations. Defaults to none.", maxArrayItems),
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     emptySet,
				Validators:  []validator.Set{setvalidator.SizeAtMost(maxArrayItems)},
			},
			"installation_redirect_url": schema.StringAttribute{
				Description: "The URL users are sent to after they install the app on a team or update the " +
					"installation, under the same rules as redirect_uris. Defaults to empty, for no redirect.",
				Optional: true,
				Computed: true,
				Default:  emptyString,
			},
			"created_at": schema.StringAttribute{
				Description:   "The app creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Description:   "The app last update timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{common.UseStateForUnknownUnlessUpdating()},
			},
			"project_id": common.ProjectIDAttribute(),
		},
	}
}

func (r *appResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if clients := configure(req, resp); clients != nil {
		r.clients = clients
	}
}

func (r *appResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan appResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := appsClient(r.clients, plan.ProjectID, appResourceName, &resp.Diagnostics)
	if !ok {
		return
	}

	appID := plan.ID.ValueString()
	if plan.ID.IsNull() || plan.ID.IsUnknown() {
		appID = id.Unique()
	}
	f := fieldsFrom(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	app, err := createApp(client, appID, f)
	if err != nil {
		resp.Diagnostics.AddError("Error creating app", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapAppToState(ctx, app, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The create route takes neither installation settings nor labels, so
	// they take a second and third call. The app is saved first: if one of
	// those fails, it is tainted and replaced on the next apply rather than
	// left on the server with nothing in state pointing at it.
	needsUpdate := len(f.installationScopes) > 0 || f.installationRedirectURL != ""
	needsLabels := len(f.labels) > 0
	if needsUpdate || needsLabels {
		resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}
	if needsUpdate {
		app, err = updateApp(client, app.Id, f)
		if err != nil {
			resp.Diagnostics.AddError("Error setting app installation settings", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
			return
		}
	}
	if needsLabels {
		app, err = client.UpdateLabels(app.Id, f.labels)
		if err != nil {
			resp.Diagnostics.AddError("Error setting app labels", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
			return
		}
	}

	if needsUpdate || needsLabels {
		resp.Diagnostics.Append(mapAppToState(ctx, app, &plan)...)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *appResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state appResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := appsClient(r.clients, state.ProjectID, appResourceName, &resp.Diagnostics)
	if !ok {
		return
	}

	app, err := client.Get(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading app", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapAppToState(ctx, app, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *appResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state appResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := appsClient(r.clients, plan.ProjectID, appResourceName, &resp.Diagnostics)
	if !ok {
		return
	}
	f := fieldsFrom(ctx, plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	appID := plan.ID.ValueString()

	app, err := updateApp(client, appID, f)
	if err != nil {
		resp.Diagnostics.AddError("Error updating app", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
		return
	}
	if !plan.Labels.Equal(state.Labels) {
		app, err = client.UpdateLabels(appID, f.labels)
		if err != nil {
			resp.Diagnostics.AddError("Error updating app labels", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
			return
		}
	}
	if teamID := plan.TeamID; !teamID.IsNull() && !teamID.IsUnknown() && teamID.ValueString() != app.TeamId {
		app, err = client.UpdateTeam(appID, teamID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error transferring app to team", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
			return
		}
	}

	plan.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapAppToState(ctx, app, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *appResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state appResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := appsClient(r.clients, state.ProjectID, appResourceName, &resp.Diagnostics)
	if !ok {
		return
	}

	// Appwrite deletes the app's secrets, keys and installations, and revokes
	// every token issued to it, along with the app.
	_, err := client.Delete(state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting app", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(appResourceName, appScopes...)))
	}
}

func (r *appResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importState(ctx, req, resp, "project_id", "id")
}

// appFields is the plan in the shape the API takes.
type appFields struct {
	name                    string
	appType                 string
	enabled                 bool
	redirectURIs            []string
	postLogoutRedirectURIs  []string
	deviceFlow              bool
	description             string
	tagline                 string
	clientURI               string
	logoURI                 string
	privacyPolicyURL        string
	termsURL                string
	supportURL              string
	dataDeletionURL         string
	contacts                []string
	tags                    []string
	images                  []string
	labels                  []string
	teamID                  string
	installationScopes      []string
	installationRedirectURL string
}

func fieldsFrom(ctx context.Context, plan appResourceModel, diags *diag.Diagnostics) appFields {
	return appFields{
		name:                    plan.Name.ValueString(),
		appType:                 plan.Type.ValueString(),
		enabled:                 plan.Enabled.ValueBool(),
		redirectURIs:            stringsFrom(ctx, plan.RedirectURIs, diags),
		postLogoutRedirectURIs:  stringsFrom(ctx, plan.PostLogoutRedirectURIs, diags),
		deviceFlow:              plan.DeviceFlow.ValueBool(),
		description:             plan.Description.ValueString(),
		tagline:                 plan.Tagline.ValueString(),
		clientURI:               plan.ClientURI.ValueString(),
		logoURI:                 plan.LogoURI.ValueString(),
		privacyPolicyURL:        plan.PrivacyPolicyURL.ValueString(),
		termsURL:                plan.TermsURL.ValueString(),
		supportURL:              plan.SupportURL.ValueString(),
		dataDeletionURL:         plan.DataDeletionURL.ValueString(),
		contacts:                stringsFrom(ctx, plan.Contacts, diags),
		tags:                    stringsFrom(ctx, plan.Tags, diags),
		images:                  stringsFrom(ctx, plan.Images, diags),
		labels:                  stringsFrom(ctx, plan.Labels, diags),
		teamID:                  plan.TeamID.ValueString(),
		installationScopes:      stringsFrom(ctx, plan.InstallationScopes, diags),
		installationRedirectURL: plan.InstallationRedirectURL.ValueString(),
	}
}

// createApp creates the app with everything the create route takes.
func createApp(client *apps.Apps, appID string, f appFields) (*models.App, error) {
	opts := []apps.CreateOption{
		client.WithCreateType(f.appType),
		client.WithCreateEnabled(f.enabled),
		client.WithCreatePostLogoutRedirectUris(f.postLogoutRedirectURIs),
		client.WithCreateDeviceFlow(f.deviceFlow),
		client.WithCreateDescription(f.description),
		client.WithCreateTagline(f.tagline),
		client.WithCreateClientUri(f.clientURI),
		client.WithCreateLogoUri(f.logoURI),
		client.WithCreatePrivacyPolicyUrl(f.privacyPolicyURL),
		client.WithCreateTermsUrl(f.termsURL),
		client.WithCreateSupportUrl(f.supportURL),
		client.WithCreateDataDeletionUrl(f.dataDeletionURL),
		client.WithCreateContacts(f.contacts),
		client.WithCreateTags(f.tags),
		client.WithCreateImages(f.images),
	}
	if f.teamID != "" {
		opts = append(opts, client.WithCreateTeamId(f.teamID))
	}
	return client.Create(appID, f.name, f.redirectURIs, opts...)
}

// updateApp writes every setting the update route holds. The route replaces
// the whole app, putting anything it is not sent back to its default, so
// leaving out an unchanged argument would reset it.
func updateApp(client *apps.Apps, appID string, f appFields) (*models.App, error) {
	return client.Update(appID, f.name,
		client.WithUpdateType(f.appType),
		client.WithUpdateEnabled(f.enabled),
		client.WithUpdateRedirectUris(f.redirectURIs),
		client.WithUpdatePostLogoutRedirectUris(f.postLogoutRedirectURIs),
		client.WithUpdateDeviceFlow(f.deviceFlow),
		client.WithUpdateDescription(f.description),
		client.WithUpdateTagline(f.tagline),
		client.WithUpdateClientUri(f.clientURI),
		client.WithUpdateLogoUri(f.logoURI),
		client.WithUpdatePrivacyPolicyUrl(f.privacyPolicyURL),
		client.WithUpdateTermsUrl(f.termsURL),
		client.WithUpdateSupportUrl(f.supportURL),
		client.WithUpdateDataDeletionUrl(f.dataDeletionURL),
		client.WithUpdateContacts(f.contacts),
		client.WithUpdateTags(f.tags),
		client.WithUpdateImages(f.images),
		client.WithUpdateInstallationScopes(f.installationScopes),
		client.WithUpdateInstallationRedirectUrl(f.installationRedirectURL),
	)
}

func mapAppToState(ctx context.Context, app *models.App, model *appResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	model.ID = types.StringValue(app.Id)
	model.Name = types.StringValue(app.Name)
	model.Type = types.StringValue(app.Type)
	model.Enabled = types.BoolValue(app.Enabled)
	model.DeviceFlow = types.BoolValue(app.DeviceFlow)
	model.Description = types.StringValue(app.Description)
	model.Tagline = types.StringValue(app.Tagline)
	model.ClientURI = types.StringValue(app.ClientUri)
	model.LogoURI = types.StringValue(app.LogoUri)
	model.PrivacyPolicyURL = types.StringValue(app.PrivacyPolicyUrl)
	model.TermsURL = types.StringValue(app.TermsUrl)
	model.SupportURL = types.StringValue(app.SupportUrl)
	model.DataDeletionURL = types.StringValue(app.DataDeletionUrl)
	model.InstallationRedirectURL = types.StringValue(app.InstallationRedirectUrl)
	model.CreatedAt = types.StringValue(app.CreatedAt)
	model.UpdatedAt = types.StringValue(app.UpdatedAt)

	// An app created with an API key and no team has neither a team nor a
	// user as its owner, and reads back an empty team ID.
	if app.TeamId == "" {
		model.TeamID = types.StringNull()
	} else {
		model.TeamID = types.StringValue(app.TeamId)
	}

	list := func(values []string) types.List {
		value, d := types.ListValueFrom(ctx, types.StringType, nonNil(values))
		diags.Append(d...)
		return value
	}
	set := func(values []string) types.Set {
		value, d := types.SetValueFrom(ctx, types.StringType, nonNil(values))
		diags.Append(d...)
		return value
	}
	model.RedirectURIs = list(app.RedirectUris)
	model.PostLogoutRedirectURIs = list(app.PostLogoutRedirectUris)
	model.Contacts = list(app.Contacts)
	model.Tags = list(app.Tags)
	model.Images = list(app.Images)
	model.Labels = set(configurableLabels(app.Labels))
	model.InstallationScopes = set(app.InstallationScopes)
	return diags
}

// configurableLabels drops the label only the server can set, which the
// labels route keeps however it is called. Reporting it would be a diff
// nothing could resolve.
func configurableLabels(labels []string) []string {
	kept := make([]string, 0, len(labels))
	for _, label := range labels {
		if label != labelOAuthDCR {
			kept = append(kept, label)
		}
	}
	return kept
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
