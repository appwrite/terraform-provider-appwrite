package team

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// prefsDescription opens the description of prefs on the resource and the data
// source.
const prefsDescription = "The team's preferences, shared by every member, as a JSON-encoded object. Use jsonencode " +
	"to write it and jsondecode to read it."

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

// importedKey marks, in private state, a membership that was imported rather
// than created by this resource.
const importedKey = "imported"

// requiresReplaceUnlessAdopting forces replacement when a creation argument
// changes, except for an imported membership's first plan.
//
// Import has no way to recover whether a membership was created from a user
// ID, an email address or a phone number, so it leaves email, phone and name
// null. Without this, a configuration giving any of them would plan to
// replace the membership it was just imported for. Update checks that an
// adopted email or phone actually belongs to the membership's user.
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
