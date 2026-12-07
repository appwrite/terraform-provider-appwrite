package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// An installation grants an app a team's authority: the scopes the app asks
// for, and any authorization details the installer adds. A project's teams
// install the project's apps; an organization installs apps registered on the
// console. Both are the same record behind different routes, so they share
// the attributes and their handling here.

// maxDetailsLength is the most the authorizationDetails parameter accepts.
const maxDetailsLength = 16384

// emptyDetails is what Appwrite stores when no authorization details are given.
const emptyDetails = "[]"

// installationFields is what both installation resources hold about an
// installation besides where it is.
type installationFields struct {
	ID                   types.String
	AppID                types.String
	AuthorizationDetails types.String
	Scopes               types.Set
	CreatedAt            types.String
	UpdatedAt            types.String
}

// installationAttributes returns the schema attributes both installation
// resources share. owner names what the app is installed on.
func installationAttributes(owner string) map[string]schema.Attribute {
	unchanging := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	return map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Description:   "The installation ID, assigned by Appwrite.",
			Computed:      true,
			PlanModifiers: unchanging,
		},
		"app_id": schema.StringAttribute{
			Description: "The ID of the app to install. Appwrite reports a disabled app as not found. " +
				common.ForcesReplacementNote,
			Required:      true,
			PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
		},
		"authorization_details": schema.StringAttribute{
			Description: fmt.Sprintf("Authorization details granted to the app with the installation, as a "+
				"JSON array of objects that each have a string `type` and fields the app defines, up to %d "+
				"characters. Use jsonencode to build it. Changing it updates the installation in place, which "+
				"also grants the scopes the app now asks for and revokes the app's access tokens for the %s. "+
				"Defaults to none.", maxDetailsLength, owner),
			Optional:   true,
			Validators: []validator.String{detailsValidator{}},
		},
		"scopes": schema.SetAttribute{
			Description: "The scopes granted to the app: those its installation_scopes held when the " +
				"installation was created or last updated.",
			Computed:    true,
			ElementType: types.StringType,
		},
		"created_at": schema.StringAttribute{
			Description:   "The installation creation timestamp in ISO 8601 format.",
			Computed:      true,
			PlanModifiers: unchanging,
		},
		"updated_at": schema.StringAttribute{
			Description:   "The installation last update timestamp in ISO 8601 format.",
			Computed:      true,
			PlanModifiers: []planmodifier.String{common.UseStateForUnknownUnlessUpdating()},
		},
	}
}

// detailsToSend returns the authorization details to send on update. Leaving
// them out of the request keeps what the server holds, so details removed
// from the configuration are sent as an empty array instead.
func detailsToSend(details types.String) string {
	if details.IsNull() || details.IsUnknown() {
		return emptyDetails
	}
	return details.ValueString()
}

// mapInstallation copies an installation into the shared fields.
// Authorization details already in the model are kept when they hold the same
// entries, so the configured spelling survives a refresh.
func mapInstallation(ctx context.Context, installation *models.AppInstallation, fields *installationFields) diag.Diagnostics {
	var diags diag.Diagnostics
	fields.ID = types.StringValue(installation.Id)
	fields.AppID = types.StringValue(installation.AppId)
	fields.CreatedAt = types.StringValue(installation.CreatedAt)
	fields.UpdatedAt = types.StringValue(installation.UpdatedAt)

	scopes := installation.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	set, d := types.SetValueFrom(ctx, types.StringType, scopes)
	diags.Append(d...)
	fields.Scopes = set

	// The SDK decodes the details through float64, which rounds large
	// integers, so they are read from the raw response instead.
	var body struct {
		AuthorizationDetails json.RawMessage `json:"authorizationDetails"`
	}
	if err := installation.Decode(&body); err != nil {
		diags.AddError("Error reading installation", fmt.Sprintf("decoding the installation: %s", err))
		return diags
	}
	details, err := detailsForState(fields.AuthorizationDetails, body.AuthorizationDetails)
	if err != nil {
		diags.AddError("Error reading installation", err.Error())
		return diags
	}
	fields.AuthorizationDetails = details
	return diags
}

// detailsForState chooses what to store for the authorization details the
// server returned. Details equal to the prior value keep its spelling; none
// at all are stored as null, matching a configuration that omits them; any
// others are stored in canonical form.
func detailsForState(prior types.String, raw json.RawMessage) (types.String, error) {
	if len(raw) == 0 || string(raw) == "null" {
		raw = json.RawMessage(emptyDetails)
	}
	actual, err := canonicalDetails(string(raw))
	if err != nil {
		return types.StringNull(), fmt.Errorf("decoding the installation's authorization details: %w", err)
	}
	if !prior.IsNull() && !prior.IsUnknown() {
		if configured, err := canonicalDetails(prior.ValueString()); err == nil && configured == actual {
			return prior, nil
		}
	}
	if actual == emptyDetails {
		return types.StringNull(), nil
	}
	return types.StringValue(actual), nil
}

// canonicalDetails re-encodes a JSON array with sorted keys and numbers
// written the way jsonencode writes them, so equal details compare equal
// however they were spelled.
func canonicalDetails(s string) (string, error) {
	value, err := common.DecodeJSONValue([]byte(s))
	if err != nil {
		return "", err
	}
	if _, ok := value.([]interface{}); !ok {
		return "", errors.New("authorization details must be a JSON array")
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

// checkDetails applies the API's rule for authorization details: a JSON
// array whose entries are objects with a non-empty string type.
func checkDetails(s string) error {
	if len(s) > maxDetailsLength {
		return fmt.Errorf("must be at most %d characters, got %d", maxDetailsLength, len(s))
	}
	var entries []interface{}
	if err := json.Unmarshal([]byte(s), &entries); err != nil || entries == nil {
		return errors.New("must be a JSON array")
	}
	for i, entry := range entries {
		object, ok := entry.(map[string]interface{})
		if !ok {
			return fmt.Errorf("entry %d must be an object", i)
		}
		if kind, ok := object["type"].(string); !ok || kind == "" {
			return fmt.Errorf("entry %d must have a non-empty string \"type\"", i)
		}
	}
	return nil
}

// detailsValidator rejects authorization details the API would refuse, at
// plan time rather than once the apply is under way.
type detailsValidator struct{}

func (detailsValidator) Description(context.Context) string {
	return "value must be a JSON array of objects that each have a non-empty string type"
}

func (v detailsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (detailsValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if err := checkDetails(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid authorization details", "authorization_details "+err.Error()+".")
	}
}

// installHint explains the errors a create most often meets.
func installHint(err error, importID string) string {
	switch common.ErrorType(err) {
	case "app_installation_already_exists":
		return "\n\nThe app is already installed there. To manage that installation, import it with the ID " + importID + "."
	case "app_not_found":
		return "\n\nAppwrite also reports a disabled app as not found."
	default:
		return ""
	}
}
