package file

import (
	"context"
	"fmt"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/tokens"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const tokenResourceName = "appwrite_storage_file_token"

var tokenScopes = []string{"tokens.read", "tokens.write"}

var (
	_ resource.Resource                = &tokenResource{}
	_ resource.ResourceWithConfigure   = &tokenResource{}
	_ resource.ResourceWithImportState = &tokenResource{}
)

type tokenResource struct {
	clients *common.AppwriteClients
}

type tokenResourceModel struct {
	ID         types.String `tfsdk:"id"`
	BucketID   types.String `tfsdk:"bucket_id"`
	FileID     types.String `tfsdk:"file_id"`
	Expire     types.String `tfsdk:"expire"`
	Secret     types.String `tfsdk:"secret"`
	AccessedAt types.String `tfsdk:"accessed_at"`
	CreatedAt  types.String `tfsdk:"created_at"`
	ProjectID  types.String `tfsdk:"project_id"`
}

func NewTokenResource() resource.Resource {
	return &tokenResource{}
}

func (r *tokenResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_storage_file_token"
}

func (r *tokenResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a token for a file in an Appwrite storage bucket. Anyone holding the token's secret " +
			"can view or download the file, whatever the bucket's and file's permissions say.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The token ID, assigned by Appwrite.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"bucket_id": schema.StringAttribute{
				Description:   "The ID of the bucket holding the file. " + common.ForcesReplacementNote,
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"file_id": schema.StringAttribute{
				Description:   "The ID of the file the token grants access to. " + common.ForcesReplacementNote,
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"expire": schema.StringAttribute{
				Description: "When the token stops working, as an RFC 3339 timestamp such as " +
					"`2030-01-01T00:00:00Z`. Appwrite refuses a time in the past. Omit for a token that never " +
					"expires; removing it from a token that has one makes the token permanent. Updated in place.",
				Optional:   true,
				Validators: []validator.String{common.RFC3339Validator()},
			},
			"secret": schema.StringAttribute{
				Description: "The token's secret, a JWT to pass as the `token` query parameter of the file's view, " +
					"download or preview URL. It encodes the expiry, so it changes whenever `expire` does.",
				Computed:  true,
				Sensitive: true,
				PlanModifiers: []planmodifier.String{
					common.UseStateForUnknownUnlessUpdating(),
				},
			},
			"accessed_at": schema.StringAttribute{
				Description: "When the token was last used, in ISO 8601 format. Appwrite updates it at most " +
					"once a day. Empty until the token is first used.",
				Computed: true,
				PlanModifiers: []planmodifier.String{
					common.UseStateForUnknownUnlessUpdating(),
				},
			},
			"created_at": schema.StringAttribute{
				Description:   "The token creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": common.ProjectIDAttribute(),
		},
	}
}

func (r *tokenResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *tokenResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan tokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	var opts []tokens.CreateFileTokenOption
	if !plan.Expire.IsNull() {
		opts = append(opts, client.WithCreateFileTokenExpire(plan.Expire.ValueString()))
	}

	token, err := client.CreateFileToken(plan.BucketID.ValueString(), plan.FileID.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error creating file token", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(tokenResourceName, tokenScopes...)))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapTokenToState(token, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tokenResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state tokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	// Deleting a file or its bucket leaves its tokens behind, so a token reads
	// back for as long as nobody deletes the token itself.
	token, err := client.Get(state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading file token", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(tokenResourceName, tokenScopes...)))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapTokenToState(token, &state)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *tokenResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan tokenResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	projectID, client, ok := r.client(plan.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	// The route always writes expire: leaving it out sets it to null, which
	// is how a token is made permanent again.
	var opts []tokens.UpdateOption
	if !plan.Expire.IsNull() {
		opts = append(opts, client.WithUpdateExpire(plan.Expire.ValueString()))
	}

	token, err := client.Update(plan.ID.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error updating file token", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(tokenResourceName, tokenScopes...)))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	resp.Diagnostics.Append(mapTokenToState(token, &plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *tokenResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state tokenResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	_, client, ok := r.client(state.ProjectID, &resp.Diagnostics)
	if !ok {
		return
	}

	_, err := client.Delete(state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting file token", common.FormatErrorWithAuthGuidance(err, common.ProjectCredentialGuidance(tokenResourceName, tokenScopes...)))
	}
}

// ImportState takes the token ID alone, optionally after the project ID: the
// token names its own bucket and file, and Read fills them in.
func (r *tokenResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	const expected = "token_id or project_id/token_id"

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
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	default:
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected %s, got: %s", expected, req.ID))
	}
}

func (r *tokenResource) client(projectID types.String, diags *diag.Diagnostics) (string, *tokens.Tokens, bool) {
	resolved, err := common.ResolveProjectID(r.clients, projectID)
	if err != nil {
		diags.AddError("Error resolving project ID", err.Error())
		return "", nil, false
	}
	if err := common.ValidateProjectCredential(r.clients, tokenResourceName, tokenScopes...); err != nil {
		diags.AddError("Invalid credential", err.Error())
		return "", nil, false
	}
	return resolved, appwrite.NewTokens(r.clients.ClientForProject(resolved)), true
}

// tokenResourceType is the only kind of resource Appwrite issues tokens for.
const tokenResourceType = "files"

// mapTokenToState copies a token into the model. Appwrite reports the file as
// one resource ID, bucket_id:file_id, which is split back into the two
// arguments so that an imported token gets them too.
func mapTokenToState(token *models.ResourceToken, model *tokenResourceModel) diag.Diagnostics {
	var diags diag.Diagnostics
	bucketID, fileID, ok := splitFileResourceID(token.ResourceId)
	if token.ResourceType != tokenResourceType || !ok {
		diags.AddError("Unexpected token resource",
			fmt.Sprintf("Token %s is for %s %q, not a file in a bucket, so appwrite_storage_file_token cannot manage it.",
				token.Id, token.ResourceType, token.ResourceId))
		return diags
	}

	model.ID = types.StringValue(token.Id)
	model.BucketID = types.StringValue(bucketID)
	model.FileID = types.StringValue(fileID)
	model.Expire = common.TimestampForState(model.Expire, token.Expire)
	model.Secret = types.StringValue(token.Secret)
	model.AccessedAt = types.StringValue(token.AccessedAt)
	model.CreatedAt = types.StringValue(token.CreatedAt)
	return diags
}

// splitFileResourceID splits a file token's resource ID, bucket_id:file_id.
// Neither ID can hold a colon, so the first one separates them.
func splitFileResourceID(resourceID string) (bucketID, fileID string, ok bool) {
	bucketID, fileID, ok = strings.Cut(resourceID, ":")
	if !ok || bucketID == "" || fileID == "" {
		return "", "", false
	}
	return bucketID, fileID, true
}
