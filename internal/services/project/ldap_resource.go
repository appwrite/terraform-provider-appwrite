package project

import (
	"context"
	"fmt"
	"regexp"

	"github.com/appwrite/sdk-for-go/v7/models"
	sdkproject "github.com/appwrite/sdk-for-go/v7/project"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

const ldapResourceName = "appwrite_project_ldap"

// The configuration is read from GET /project and written by PATCH
// /project/ldap, which Appwrite Cloud puts behind a scope of its own.
var ldapScopes = []string{scopeProjectRead, "project.ldap.write"}

// The values Appwrite Cloud's LDAP client uses when the configuration does
// not say otherwise, from Appwrite\Cloud\Auth\LDAP\Client.
const (
	ldapEncryptionNone     = "none"
	ldapEncryptionLDAPS    = "ldaps"
	ldapEncryptionStartTLS = "starttls"

	ldapPortLDAPS = 636
	ldapPortLDAP  = 389

	defaultLDAPTimeout        = 10
	maxLDAPTimeout            = 30
	maxLDAPHosts              = 10
	defaultLDAPUserFilter     = "(uid={username})"
	defaultLDAPIDAttribute    = "entryUUID"
	defaultLDAPEmailAttribute = "mail"
	defaultLDAPNameAttribute  = "cn"
)

var ldapEncryptions = []string{ldapEncryptionNone, ldapEncryptionLDAPS, ldapEncryptionStartTLS}

// ldapHostPattern rejects what Appwrite would store differently from how it
// was sent: it trims whitespace and strips the brackets from an IPv6 address.
// A scheme or path is refused by the server anyway.
var ldapHostPattern = regexp.MustCompile(`^[^\s\[\]/]+$`)

// ldapUserFilterPattern is the one rule of the user filter a pattern can
// check: the username placeholder must appear.
var ldapUserFilterPattern = regexp.MustCompile(`\{username\}`)

var (
	_ resource.Resource                = &ldapResource{}
	_ resource.ResourceWithConfigure   = &ldapResource{}
	_ resource.ResourceWithImportState = &ldapResource{}
	_ resource.ResourceWithModifyPlan  = &ldapResource{}
)

type ldapResource struct {
	clients *common.AppwriteClients
}

type ldapResourceModel struct {
	ID                    types.String `tfsdk:"id"`
	ProjectID             types.String `tfsdk:"project_id"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	Hosts                 types.List   `tfsdk:"hosts"`
	Port                  types.Int64  `tfsdk:"port"`
	Encryption            types.String `tfsdk:"encryption"`
	Verification          types.Bool   `tfsdk:"verification"`
	Certificate           types.String `tfsdk:"certificate"`
	Timeout               types.Int64  `tfsdk:"timeout"`
	BaseDN                types.String `tfsdk:"base_dn"`
	BindDN                types.String `tfsdk:"bind_dn"`
	BindPasswordWO        types.String `tfsdk:"bind_password_wo"`
	BindPasswordWOVersion types.Int64  `tfsdk:"bind_password_wo_version"`
	UserFilter            types.String `tfsdk:"user_filter"`
	RequiredGroupDN       types.String `tfsdk:"required_group_dn"`
	IDAttribute           types.String `tfsdk:"id_attribute"`
	EmailAttribute        types.String `tfsdk:"email_attribute"`
	NameAttribute         types.String `tfsdk:"name_attribute"`
	PhoneAttribute        types.String `tfsdk:"phone_attribute"`
}

func NewLDAPResource() resource.Resource {
	return &ldapResource{}
}

func (r *ldapResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_project_ldap"
}

func (r *ldapResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a project's LDAP directory, which users can sign in with using their directory " +
			"username and password. Appwrite Cloud only. Every project has one LDAP configuration, so creating " +
			"this resource takes it over rather than creating anything, and destroying it disables LDAP sign-in " +
			"and clears the configuration. Use one per project: two would overwrite each other.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   projectIDDescription,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": common.ProjectIDAttribute(),
			"enabled": schema.BoolAttribute{
				Description: "Whether users can sign in with the directory. While it is true, Appwrite connects " +
					"to the directory and binds as the service account whenever the configuration is saved, and " +
					"rejects a configuration that fails. Enabling it needs the project's LDAP add-on. Defaults " +
					"to `true`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"hosts": schema.ListAttribute{
				Description: fmt.Sprintf("The directory's host names or IP addresses, without a scheme or port, "+
					"tried in order until one answers. Up to %d. Write an IPv6 address without brackets. Appwrite "+
					"refuses a host that resolves to a private address.", maxLDAPHosts),
				Required:    true,
				ElementType: types.StringType,
				Validators: []validator.List{
					listvalidator.SizeBetween(1, maxLDAPHosts),
					listvalidator.ValueStringsAre(
						stringvalidator.LengthBetween(1, 253),
						stringvalidator.RegexMatches(ldapHostPattern,
							"must be a host name or IP address, without brackets, whitespace, a scheme or a path"),
					),
				},
			},
			"port": schema.Int64Attribute{
				Description: fmt.Sprintf("The directory's port. Defaults to %d with `ldaps` encryption and %d "+
					"otherwise.", ldapPortLDAPS, ldapPortLDAP),
				Optional:   true,
				Computed:   true,
				Validators: []validator.Int64{int64validator.Between(1, 65535)},
			},
			"encryption": schema.StringAttribute{
				Description: "How the connection is encrypted: `ldaps` for TLS from the first byte, `starttls` to " +
					"upgrade a plain connection, or `none`, for a trusted network only. Defaults to `ldaps`.",
				Optional:   true,
				Computed:   true,
				Default:    stringdefault.StaticString(ldapEncryptionLDAPS),
				Validators: []validator.String{stringvalidator.OneOf(ldapEncryptions...)},
			},
			"verification": schema.BoolAttribute{
				Description: "Whether the directory's certificate is verified. Has no effect with `none` " +
					"encryption. Defaults to `true`.",
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
			},
			"certificate": schema.StringAttribute{
				Description: "The certificate, in PEM format, of the authority that signed the directory's " +
					"certificate, or the directory's own certificate when it is self-signed. Several can follow " +
					"one another. Without it, the system's trusted authorities are used.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.LengthAtMost(16384)},
			},
			"timeout": schema.Int64Attribute{
				Description: fmt.Sprintf("How many seconds to wait for the directory to connect and to answer "+
					"each operation, from 1 to %d. Defaults to `%d`.", maxLDAPTimeout, defaultLDAPTimeout),
				Optional:   true,
				Computed:   true,
				Default:    int64default.StaticInt64(defaultLDAPTimeout),
				Validators: []validator.Int64{int64validator.Between(1, maxLDAPTimeout)},
			},
			"base_dn": schema.StringAttribute{
				Description: "The subtree the user search starts from, such as `ou=people,dc=example,dc=com`.",
				Required:    true,
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 512)},
			},
			"bind_dn": schema.StringAttribute{
				Description: "The service account that searches for users, such as " +
					"`cn=appwrite,ou=services,dc=example,dc=com`. Without it, the search is anonymous.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.LengthAtMost(512)},
			},
			"bind_password_wo": schema.StringAttribute{
				Description: "The service account's password, as a write-only argument. Read from the " +
					"configuration during apply and never persisted; Appwrite never returns it either, so a " +
					"change made outside Terraform is not detected. It is sent on every apply, because Appwrite " +
					"asks for it again whenever the hosts, port, encryption, verification, certificate or bind_dn " +
					"change. Leaving it out clears it. Change bind_password_wo_version to apply a new value. " +
					"Requires Terraform 1.11 or later.",
				Optional:  true,
				Sensitive: true,
				WriteOnly: true,
				Validators: []validator.String{
					stringvalidator.LengthAtMost(256),
					stringvalidator.AlsoRequires(path.MatchRoot("bind_password_wo_version")),
				},
			},
			"bind_password_wo_version": schema.Int64Attribute{
				Description: "Increment to apply a changed bind_password_wo.",
				Optional:    true,
			},
			"user_filter": schema.StringAttribute{
				Description: "The LDAP filter that finds the user signing in. `{username}` stands for what they " +
					"type, and must appear at least once. For example `(sAMAccountName={username})` on Active " +
					"Directory, or `(|(uid={username})(mail={username}))` to accept a username or an email " +
					"address. Defaults to `" + defaultLDAPUserFilter + "`.",
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString(defaultLDAPUserFilter),
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 1024),
					stringvalidator.RegexMatches(ldapUserFilterPattern, "must contain {username}"),
				},
			},
			"required_group_dn": schema.StringAttribute{
				Description: "A group a user must belong to in order to sign in, checked on every sign-in, such " +
					"as `cn=staff,ou=groups,dc=example,dc=com`. Without it, every user the directory " +
					"authenticates can sign in.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.LengthAtMost(1024)},
			},
			"id_attribute": ldapAttributeSetting("The attribute holding an identifier that stays the same when "+
				"an entry is renamed or moved. Use `objectGUID` on Active Directory.", defaultLDAPIDAttribute),
			"email_attribute": ldapAttributeSetting("The attribute holding the user's email address.",
				defaultLDAPEmailAttribute),
			"name_attribute": ldapAttributeSetting("The attribute holding the user's display name.",
				defaultLDAPNameAttribute),
			"phone_attribute": schema.StringAttribute{
				Description: "The attribute holding the user's phone number, in international format, such as " +
					"`mobile`. Without it, the phone number is not mapped.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.LengthAtMost(128)},
			},
		},
	}
}

func ldapAttributeSetting(description, def string) schema.StringAttribute {
	return schema.StringAttribute{
		Description: fmt.Sprintf("%s Defaults to `%s`.", description, def),
		Optional:    true,
		Computed:    true,
		Default:     stringdefault.StaticString(def),
		Validators:  []validator.String{stringvalidator.LengthBetween(1, 128)},
	}
}

func (r *ldapResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

// ModifyPlan plans the default port for the planned encryption when the
// configuration leaves port out. Appwrite stores no port as "the one the
// encryption uses", but the route cannot store that again once a port was
// sent, so the provider sends the default port explicitly instead.
func (r *ldapResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	var configured types.Int64
	var encryption types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("port"), &configured)...)
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, path.Root("encryption"), &encryption)...)
	if resp.Diagnostics.HasError() || !configured.IsNull() || encryption.IsUnknown() {
		return
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("port"), defaultLDAPPort(encryption.ValueString()))...)
}

// defaultLDAPPort is the port Appwrite uses for an encryption when none is
// set.
func defaultLDAPPort(encryption string) int64 {
	if encryption == ldapEncryptionLDAPS {
		return ldapPortLDAPS
	}
	return ldapPortLDAP
}

func (r *ldapResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ldapResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	password := common.WriteOnlyValue(ctx, req.Config, "bind_password_wo", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan, password.ValueString())...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ldapResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan ldapResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	password := common.WriteOnlyValue(ctx, req.Config, "bind_password_wo", &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(r.apply(ctx, &plan, password.ValueString())...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *ldapResource) apply(ctx context.Context, plan *ldapResourceModel, password string) diag.Diagnostics {
	var diags diag.Diagnostics
	projectID, client, ok := r.client(plan.ProjectID, &diags)
	if !ok {
		return diags
	}
	settings, d := plan.settings(ctx, password)
	diags.Append(d...)
	if diags.HasError() {
		return diags
	}

	// The route writes the project's auth settings as well as its LDAP
	// configuration, from the copy it read, so it takes the same lock as
	// the auth methods and policies.
	unlock := lockAuthSettings(projectID)
	updated, err := updateLDAP(client, settings)
	unlock()
	if err != nil {
		diags.AddError("Error updating project LDAP configuration", r.formatError(err))
		return diags
	}

	plan.ProjectID = types.StringValue(projectID)
	diags.Append(mapLDAPToState(ctx, updated, plan)...)
	return diags
}

func (r *ldapResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ldapResourceModel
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
		resp.Diagnostics.AddError("Error reading project LDAP configuration", r.formatError(err))
		return
	}
	// A project with no hosts and LDAP off has never been configured, or was
	// reset. Either way there is nothing here to manage.
	if !ldapConfigured(current) {
		resp.State.RemoveResource(ctx)
		return
	}

	state.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapLDAPToState(ctx, current, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete disables LDAP sign-in and puts every setting back to what a project
// that never configured LDAP reports. The port is the exception: the route
// cannot store "no port", so it is set to the default for ldaps, which is the
// port Appwrite would use anyway.
func (r *ldapResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ldapResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	unlock := lockAuthSettings(projectID)
	_, err := updateLDAP(client, resetLDAPSettings)
	unlock()
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error resetting project LDAP configuration", r.formatError(err))
	}
}

func (r *ldapResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProjectSettings(ctx, req, resp)
}

func (r *ldapResource) client(configured types.String, diags *diag.Diagnostics) (string, *sdkproject.Project, bool) {
	projectID, err := common.ResolveProjectID(r.clients, configured)
	if err != nil {
		diags.AddError("Missing project_id", err.Error())
		return "", nil, false
	}
	client, err := projectSettingsClient(r.clients, ldapResourceName, projectID, ldapScopes...)
	if err != nil {
		diags.AddError("Unsupported Appwrite credential", err.Error())
		return "", nil, false
	}
	return projectID, client, true
}

func (r *ldapResource) formatError(err error) string {
	formatted := common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(ldapResourceName, ldapScopes...))
	switch common.ErrorType(err) {
	case "ldap_addon_required":
		return formatted + "\n\nEnabling LDAP sign-in needs the project's LDAP add-on. Turn it on in the " +
			"project's settings in the Console, or apply with enabled = false to save the configuration " +
			"without connecting."
	case "general_route_not_found":
		return formatted + "\n\nLDAP sign-in is available on Appwrite Cloud only."
	}
	return formatted
}

// ldapSettings is what an LDAP update sends. Every field is sent on every
// update, so a value removed from the configuration is reset on the server
// rather than left as it was: the route keeps the stored value of any field
// it is not sent.
type ldapSettings struct {
	Enabled         bool
	Hosts           []string
	Port            int
	Encryption      string
	Verification    bool
	Certificate     string
	Timeout         int
	BaseDN          string
	BindDN          string
	BindPassword    string
	UserFilter      string
	RequiredGroupDN string
	IDAttribute     string
	EmailAttribute  string
	NameAttribute   string
	PhoneAttribute  string
}

// resetLDAPSettings is a configuration that was never set. An empty user
// filter is how the route stores its default.
var resetLDAPSettings = ldapSettings{
	Hosts:          []string{},
	Port:           ldapPortLDAPS,
	Encryption:     ldapEncryptionLDAPS,
	Verification:   true,
	Timeout:        defaultLDAPTimeout,
	IDAttribute:    defaultLDAPIDAttribute,
	EmailAttribute: defaultLDAPEmailAttribute,
	NameAttribute:  defaultLDAPNameAttribute,
}

func updateLDAP(client *sdkproject.Project, s ldapSettings) (*models.Project, error) {
	return client.UpdateLDAP(
		client.WithUpdateLDAPEnabled(s.Enabled),
		client.WithUpdateLDAPHosts(s.Hosts),
		client.WithUpdateLDAPPort(s.Port),
		client.WithUpdateLDAPEncryption(s.Encryption),
		client.WithUpdateLDAPVerification(s.Verification),
		client.WithUpdateLDAPCertificate(s.Certificate),
		client.WithUpdateLDAPTimeout(s.Timeout),
		client.WithUpdateLDAPBaseDn(s.BaseDN),
		client.WithUpdateLDAPBindDn(s.BindDN),
		// Always sent: the route refuses a change to how the directory is
		// reached without it whenever a password is stored, and an empty one
		// clears it.
		client.WithUpdateLDAPBindPassword(s.BindPassword),
		client.WithUpdateLDAPUserFilter(s.UserFilter),
		client.WithUpdateLDAPRequiredGroupDn(s.RequiredGroupDN),
		client.WithUpdateLDAPIdAttribute(s.IDAttribute),
		client.WithUpdateLDAPEmailAttribute(s.EmailAttribute),
		client.WithUpdateLDAPNameAttribute(s.NameAttribute),
		client.WithUpdateLDAPPhoneAttribute(s.PhoneAttribute),
	)
}

// settings builds the update request. Optional attributes left out of the
// configuration are sent empty, which is what clears them.
func (m ldapResourceModel) settings(ctx context.Context, password string) (ldapSettings, diag.Diagnostics) {
	hosts := []string{}
	diags := m.Hosts.ElementsAs(ctx, &hosts, false)
	return ldapSettings{
		Enabled:         m.Enabled.ValueBool(),
		Hosts:           hosts,
		Port:            int(m.Port.ValueInt64()),
		Encryption:      m.Encryption.ValueString(),
		Verification:    m.Verification.ValueBool(),
		Certificate:     m.Certificate.ValueString(),
		Timeout:         int(m.Timeout.ValueInt64()),
		BaseDN:          m.BaseDN.ValueString(),
		BindDN:          m.BindDN.ValueString(),
		BindPassword:    password,
		UserFilter:      m.UserFilter.ValueString(),
		RequiredGroupDN: m.RequiredGroupDN.ValueString(),
		IDAttribute:     m.IDAttribute.ValueString(),
		EmailAttribute:  m.EmailAttribute.ValueString(),
		NameAttribute:   m.NameAttribute.ValueString(),
		PhoneAttribute:  m.PhoneAttribute.ValueString(),
	}, diags
}

// ldapConfigured reports whether a project has an LDAP configuration to
// manage.
func ldapConfigured(p *models.Project) bool {
	return p.LdapEnabled || len(p.LdapHosts) > 0
}

// mapLDAPToState copies the project's LDAP fields into the model. The bind
// password is left alone: Appwrite always returns it empty.
func mapLDAPToState(ctx context.Context, p *models.Project, model *ldapResourceModel) diag.Diagnostics {
	hosts := p.LdapHosts
	if hosts == nil {
		hosts = []string{}
	}
	list, diags := types.ListValueFrom(ctx, types.StringType, hosts)
	model.ID = types.StringValue(p.Id)
	model.Enabled = types.BoolValue(p.LdapEnabled)
	model.Hosts = list
	model.Port = types.Int64Value(int64(p.LdapPort))
	model.Encryption = types.StringValue(p.LdapEncryption)
	model.Verification = types.BoolValue(p.LdapVerification)
	model.Certificate = optionalString(model.Certificate, p.LdapCertificate)
	model.Timeout = types.Int64Value(int64(p.LdapTimeout))
	model.BaseDN = types.StringValue(p.LdapBaseDn)
	model.BindDN = optionalString(model.BindDN, p.LdapBindDn)
	model.UserFilter = types.StringValue(p.LdapUserFilter)
	model.RequiredGroupDN = optionalString(model.RequiredGroupDN, p.LdapRequiredGroupDn)
	model.IDAttribute = types.StringValue(p.LdapIdAttribute)
	model.EmailAttribute = types.StringValue(p.LdapEmailAttribute)
	model.NameAttribute = types.StringValue(p.LdapNameAttribute)
	model.PhoneAttribute = optionalString(model.PhoneAttribute, p.LdapPhoneAttribute)
	return diags
}
