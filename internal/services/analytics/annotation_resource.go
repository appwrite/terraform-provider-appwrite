package analytics

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/analytics"
	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/sdk-for-go/v7/id"
	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const (
	maxAnnotationIDLength      = 36
	maxAnnotationContentLength = 512
)

var (
	annotationIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

	// notBlankPattern matches text with at least one character that is not
	// whitespace, which is what Appwrite requires of an annotation. It counts
	// Unicode spaces such as U+2003 as blank, as the server does.
	notBlankPattern = regexp.MustCompile(`[^\s\p{Z}]`)
)

var (
	_ resource.Resource                = &annotationResource{}
	_ resource.ResourceWithConfigure   = &annotationResource{}
	_ resource.ResourceWithImportState = &annotationResource{}
)

type annotationResource struct {
	clients *common.AppwriteClients
}

type annotationResourceModel struct {
	ID         types.String `tfsdk:"id"`
	PropertyID types.String `tfsdk:"property_id"`
	Date       types.String `tfsdk:"date"`
	Content    types.String `tfsdk:"content"`
	UserID     types.String `tfsdk:"user_id"`
	CreatedAt  types.String `tfsdk:"created_at"`
	UpdatedAt  types.String `tfsdk:"updated_at"`
	ProjectID  types.String `tfsdk:"project_id"`
}

func NewAnnotationResource() resource.Resource {
	return &annotationResource{}
}

func (r *annotationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_analytics_annotation"
}

func (r *annotationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an annotation on an Appwrite Cloud analytics property: a note that marks a point in " +
			"time on the property's charts, such as a release or a campaign launch.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The annotation ID. Generated when not set. " + common.ForcesReplacementNote,
				Optional:      true,
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace(), stringplanmodifier.UseStateForUnknown()},
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, maxAnnotationIDLength),
					stringvalidator.RegexMatches(annotationIDPattern,
						"must contain only letters, digits, periods, hyphens and underscores, and must not start with a special character"),
				},
			},
			"property_id": schema.StringAttribute{
				Description:   "The ID of the analytics property the annotation belongs to. " + common.ForcesReplacementNote,
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"date": schema.StringAttribute{
				Description: "The point in time the annotation marks, as an RFC 3339 timestamp such as " +
					"`2026-11-01T10:00:00Z`. It may be in the past or the future.",
				Required:   true,
				Validators: []validator.String{common.RFC3339Validator()},
			},
			"content": schema.StringAttribute{
				Description: fmt.Sprintf("The annotation text, up to %d characters. It must not be blank; "+
					"surrounding whitespace is kept as written.", maxAnnotationContentLength),
				Required: true,
				Validators: []validator.String{
					stringvalidator.UTF8LengthBetween(1, maxAnnotationContentLength),
					stringvalidator.RegexMatches(notBlankPattern, "must not be blank"),
				},
			},
			"user_id": schema.StringAttribute{
				Description: "The ID of the console user who created the annotation. Empty for one created with " +
					"an API key, as this resource creates them.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Description:   "The annotation creation timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Description:   "The annotation last update timestamp in ISO 8601 format.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{common.UseStateForUnknownUnlessUpdating()},
			},
			"project_id": common.ProjectIDAttribute(),
		},
	}
}

func (r *annotationResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *annotationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan annotationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, plan.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	client := appwrite.NewAnalytics(r.clients.ClientForProject(projectID))

	annotationID := plan.ID.ValueString()
	if plan.ID.IsNull() || plan.ID.IsUnknown() {
		annotationID = id.Unique()
	}

	annotation, err := client.CreateAnnotation(plan.PropertyID.ValueString(), annotationID, plan.Date.ValueString(), plan.Content.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error creating analytics annotation", common.FormatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	mapAnnotationToState(annotation, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *annotationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state annotationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, state.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	client := appwrite.NewAnalytics(r.clients.ClientForProject(projectID))

	// Deleting a property deletes its annotations, and the route reports a
	// missing property as not found too, so every 404 means the annotation
	// is gone.
	annotation, err := client.GetAnnotation(state.PropertyID.ValueString(), state.ID.ValueString())
	if err != nil {
		if common.IsNotFoundError(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Error reading analytics annotation", common.FormatError(err))
		return
	}

	state.ProjectID = types.StringValue(projectID)
	mapAnnotationToState(annotation, &state)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *annotationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state annotationResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, plan.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	client := appwrite.NewAnalytics(r.clients.ClientForProject(projectID))

	// The route changes only what it is sent, and both arguments are
	// required, so neither can be cleared by leaving it out.
	var opts []analytics.UpdateAnnotationOption
	if !plan.Date.Equal(state.Date) {
		opts = append(opts, client.WithUpdateAnnotationDate(plan.Date.ValueString()))
	}
	if !plan.Content.Equal(state.Content) {
		opts = append(opts, client.WithUpdateAnnotationContent(plan.Content.ValueString()))
	}

	annotation, err := client.UpdateAnnotation(plan.PropertyID.ValueString(), plan.ID.ValueString(), opts...)
	if err != nil {
		resp.Diagnostics.AddError("Error updating analytics annotation", common.FormatError(err))
		return
	}

	plan.ProjectID = types.StringValue(projectID)
	mapAnnotationToState(annotation, &plan)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *annotationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state annotationResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	projectID, err := common.ResolveProjectID(r.clients, state.ProjectID)
	if err != nil {
		resp.Diagnostics.AddError("Error resolving project ID", err.Error())
		return
	}
	client := appwrite.NewAnalytics(r.clients.ClientForProject(projectID))

	_, err = client.DeleteAnnotation(state.PropertyID.ValueString(), state.ID.ValueString())
	if err != nil && !common.IsNotFoundError(err) {
		resp.Diagnostics.AddError("Error deleting analytics annotation", common.FormatError(err))
	}
}

func (r *annotationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	const expected = "property_id/annotation_id or project_id/property_id/annotation_id"

	parts := strings.Split(req.ID, "/")
	for _, part := range parts {
		if part == "" {
			resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected %s, got: %s", expected, req.ID))
			return
		}
	}
	switch len(parts) {
	case 2:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("property_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[1])...)
	case 3:
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("project_id"), parts[0])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("property_id"), parts[1])...)
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), parts[2])...)
	default:
		resp.Diagnostics.AddError("Invalid import ID", fmt.Sprintf("Expected %s, got: %s", expected, req.ID))
	}
}

// mapAnnotationToState copies an annotation into the model. The date keeps
// the configuration's spelling when it names the instant Appwrite returned.
func mapAnnotationToState(annotation *models.AnalyticsAnnotation, model *annotationResourceModel) {
	model.ID = types.StringValue(annotation.Id)
	model.PropertyID = types.StringValue(annotation.PropertyId)
	model.Date = common.TimestampForState(model.Date, annotation.Date)
	model.Content = types.StringValue(annotation.Content)
	model.UserID = types.StringValue(annotation.UserId)
	model.CreatedAt = types.StringValue(annotation.CreatedAt)
	model.UpdatedAt = types.StringValue(annotation.UpdatedAt)
}
