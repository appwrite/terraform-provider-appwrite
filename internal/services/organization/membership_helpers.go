package organization

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// roleKeyPattern is Appwrite's rule for a membership role: letters, digits,
// period, hyphen and underscore, not starting with one of the last three, at
// most 81 characters.
var roleKeyPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,80}$`)

// maxRoles is the server's limit on the roles one membership can hold.
const maxRoles = 100

func roleValidators() []validator.Set {
	return []validator.Set{
		setvalidator.SizeAtMost(maxRoles),
		setvalidator.ValueStringsAre(stringvalidator.RegexMatches(roleKeyPattern,
			"must be 1 to 81 letters, digits, periods, hyphens or underscores, starting with a letter or digit")),
	}
}

// sameRoles reports whether two role lists hold the same roles, ignoring order
// and repeats.
func sameRoles(a, b []string) bool {
	a, b = uniqueRoles(a), uniqueRoles(b)
	if len(a) != len(b) {
		return false
	}
	held := make(map[string]bool, len(a))
	for _, role := range a {
		held[role] = true
	}
	for _, role := range b {
		if !held[role] {
			return false
		}
	}
	return true
}

// uniqueRoles drops repeated roles. Appwrite stores roles as an array and
// keeps duplicates sent by other clients, which a set cannot hold.
func uniqueRoles(roles []string) []string {
	seen := make(map[string]bool, len(roles))
	unique := make([]string, 0, len(roles))
	for _, role := range roles {
		if !seen[role] {
			seen[role] = true
			unique = append(unique, role)
		}
	}
	return unique
}

// importedKey marks, in private state, a membership that was imported rather
// than created by this resource.
const importedKey = "imported"

// requiresReplaceUnlessAdopting forces replacement when a creation argument
// changes, except for an imported membership's first plan.
//
// Import cannot recover whether a membership was created from a user ID or an
// email address, so it leaves email and name null. Without this, a
// configuration giving either would plan to replace the membership it was
// just imported for -- removing a member from the organization to add them
// again. Update checks that an adopted email belongs to the member.
func requiresReplaceUnlessAdopting() planmodifier.String {
	return stringplanmodifier.RequiresReplaceIf(
		func(ctx context.Context, req planmodifier.StringRequest, resp *stringplanmodifier.RequiresReplaceIfFuncResponse) {
			resp.RequiresReplace = true
			if !req.StateValue.IsNull() || req.Private == nil {
				return
			}
			imported, diags := req.Private.GetKey(ctx, importedKey)
			resp.Diagnostics.Append(diags...)
			if len(imported) > 0 {
				resp.RequiresReplace = false
			}
		},
		"Changing this forces a new resource to be created, except when it is first set on an imported membership.",
		"Changing this forces a new resource to be created, except when it is first set on an imported membership.",
	)
}
