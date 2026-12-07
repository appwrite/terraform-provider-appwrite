package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/apps"
	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// maxIDLength is the longest custom ID Appwrite accepts.
const maxIDLength = 36

var (
	// appScopes are what every Apps route checks: apps.read to read an app or
	// its secrets and keys, apps.write to change them.
	appScopes = []string{"apps.read", "apps.write"}

	idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

// idValidators mirror the API's rule for a custom ID, so a bad one fails at
// plan time rather than at create.
func idValidators() []validator.String {
	return []validator.String{
		stringvalidator.LengthBetween(1, maxIDLength),
		stringvalidator.RegexMatches(idPattern,
			"must contain only letters, digits, periods, hyphens and underscores, and must not start with a special character"),
	}
}

// configure extracts the provider's clients, as every resource here does.
func configure(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *common.AppwriteClients {
	if req.ProviderData == nil {
		return nil
	}
	clients, ok := req.ProviderData.(*common.AppwriteClients)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Resource Configure Type", fmt.Sprintf("Expected *common.AppwriteClients, got: %T", req.ProviderData))
		return nil
	}
	return clients
}

// appsClient resolves the project and returns an Apps client for it. Apps are
// stored in the project's own database, so a project key is what reaches them.
func appsClient(clients *common.AppwriteClients, projectID types.String, resourceName string, diags *diag.Diagnostics) (string, *apps.Apps, bool) {
	resolved, err := common.ResolveProjectID(clients, projectID)
	if err != nil {
		diags.AddError("Error resolving project ID", err.Error())
		return "", nil, false
	}
	if err := common.ValidateProjectCredential(clients, resourceName, appScopes...); err != nil {
		diags.AddError("Invalid credential", err.Error())
		return "", nil, false
	}
	return resolved, appwrite.NewApps(clients.ClientForProject(resolved)), true
}

// importParts splits an import ID into the named parts, optionally preceded
// by one more naming the scope (a project or an organization) the resource
// belongs to. It returns the scope, or "" when the ID leaves it to the
// provider, and the parts in order.
func importParts(id, scope string, names ...string) (string, []string, error) {
	expected := strings.Join(names, "/") + " or " + scope + "/" + strings.Join(names, "/")
	parts := strings.Split(id, "/")
	for _, part := range parts {
		if part == "" {
			return "", nil, fmt.Errorf("expected %s, got: %s", expected, id)
		}
	}
	switch len(parts) {
	case len(names):
		return "", parts, nil
	case len(names) + 1:
		return parts[0], parts[1:], nil
	default:
		return "", nil, fmt.Errorf("expected %s, got: %s", expected, id)
	}
}

// importState writes an import ID's parts to the attributes they name, and
// the scope, when the ID gives one, to scopeAttribute.
func importState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, scopeAttribute string, attributes ...string) {
	scope, parts, err := importParts(req.ID, scopeAttribute, attributes...)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import ID", err.Error())
		return
	}
	if scope != "" {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(scopeAttribute), scope)...)
	}
	for i, attribute := range attributes {
		resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root(attribute), parts[i])...)
	}
}

// stringsFrom reads a list or set of strings, never returning nil: a nil
// slice is sent as null, which the API's array parameters reject.
func stringsFrom(ctx context.Context, value interface {
	ElementsAs(context.Context, interface{}, bool) diag.Diagnostics
	IsNull() bool
	IsUnknown() bool
}, diags *diag.Diagnostics) []string {
	values := []string{}
	if value.IsNull() || value.IsUnknown() {
		return values
	}
	diags.Append(value.ElementsAs(ctx, &values, false)...)
	if values == nil {
		values = []string{}
	}
	return values
}
