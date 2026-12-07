package app

import (
	"context"

	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// A credential is a secret Appwrite generates for an app: a client secret the
// app signs users in with, or a key its backend calls Appwrite with. Both are
// created from nothing but the app's ID, cannot be changed, and are revoked by
// deleting them, so one implementation serves both.

// credential is what the routes return about a credential.
type credential struct {
	id        string
	appID     string
	secret    string
	hint      string
	createdAt string
}

// credentialKind holds what differs between client secrets and app keys.
type credentialKind struct {
	typeName    string
	noun        string
	description string
	secretDesc  string

	create func(client *apps.Apps, appID string) (credential, error)
	get    func(client *apps.Apps, appID, id string) (credential, error)
	delete func(client *apps.Apps, appID, id string) error
}

var (
	_ resource.Resource                = &credentialResource{}
	_ resource.ResourceWithConfigure   = &credentialResource{}
	_ resource.ResourceWithImportState = &credentialResource{}
)

type credentialResource struct {
	kind    credentialKind
	clients *common.AppwriteClients
}

type credentialResourceModel struct {
	ID        types.String `tfsdk:"id"`
	AppID     types.String `tfsdk:"app_id"`
	Secret    types.String `tfsdk:"secret"`
	Hint      types.String `tfsdk:"hint"`
	CreatedAt types.String `tfsdk:"created_at"`
	ProjectID types.String `tfsdk:"project_id"`
}

func (r *credentialResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + r.kind.typeName
}

func (r *credentialResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	unchanging := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		Description: r.kind.description,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The " + r.kind.noun + " ID, assigned by Appwrite.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"app_id": schema.StringAttribute{
				Description:   "The ID of the app the " + r.kind.noun + " belongs to. " + common.ForcesReplacementNote,
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"secret": schema.StringAttribute{
				Description:   r.kind.secretDesc,
				Computed:      true,
				Sensitive:     true,
				PlanModifiers: unchanging,
			},
			"hint": schema.StringAttribute{
				Description:   "The last six characters of the secret, to tell " + r.kind.noun + "s apart without revealing them.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"created_at": schema.StringAttribute{
				Description:   "The " + r.kind.noun + " creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: unchanging,
			},
			"project_id": common.ProjectIDAttribute(),
		},
	}
}

func (r *credentialResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if clients := configure(req, resp); clients != nil {
		r.clients = clients
	}
}

func (r *credentialResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan credentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := appsClient(r.clients, plan.ProjectID, "appwrite"+r.kind.typeName, &resp.Diagnostics)
	if !ok {
		return
	}

	created, err := r.kind.create(client, plan.AppID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating app "+r.kind.noun, r.formatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	mapCredentialToState(created, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *credentialResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state credentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := appsClient(r.clients, state.ProjectID, "appwrite"+r.kind.typeName, &resp.Diagnostics)
	if !ok {
		return
	}

	// A credential of a deleted app reads as app_not_found, a 404 like the
	// credential's own, so every 404 means it is gone.
	current, err := r.kind.get(client, state.AppID.ValueString(), state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading app "+r.kind.noun, r.formatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	mapCredentialToState(current, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update has nothing to do: every argument forces replacement, so the only
// changes that reach it are to computed attributes it already holds.
func (r *credentialResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan credentialResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *credentialResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state credentialResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := appsClient(r.clients, state.ProjectID, "appwrite"+r.kind.typeName, &resp.Diagnostics)
	if !ok {
		return
	}

	err := r.kind.delete(client, state.AppID.ValueString(), state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting app "+r.kind.noun, r.formatError(err))
	}
}

func (r *credentialResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importState(ctx, req, resp, "project_id", "app_id", "id")
}

func (r *credentialResource) formatError(err error) string {
	return common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance("appwrite"+r.kind.typeName, appScopes...))
}

// mapCredentialToState copies a credential into the model. The secret is kept
// when the server sends none, which is how a secret it shows only once, or
// to a caller that may not see it, reads back.
func mapCredentialToState(c credential, model *credentialResourceModel) {
	model.ID = types.StringValue(c.id)
	model.AppID = types.StringValue(c.appID)
	model.Hint = types.StringValue(c.hint)
	model.CreatedAt = types.StringValue(c.createdAt)
	if c.secret != "" {
		model.Secret = types.StringValue(c.secret)
	} else if model.Secret.IsUnknown() {
		model.Secret = types.StringNull()
	}
}
