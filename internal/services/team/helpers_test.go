package team

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestRoleKeyPattern(t *testing.T) {
	t.Parallel()

	long := "a"
	for len(long) < 81 {
		long += "b"
	}
	for _, role := range []string{"owner", "a", "A.b-c_d", "0lead", long} {
		if !roleKeyPattern.MatchString(role) {
			t.Errorf("%q should be accepted", role)
		}
	}
	// The server rejects all of these.
	for _, role := range []string{"", "_a", ".a", "-a", "has space", "a:b", "team/owner", long + "c"} {
		if roleKeyPattern.MatchString(role) {
			t.Errorf("%q should be rejected", role)
		}
	}
}

func TestUniqueRoles(t *testing.T) {
	t.Parallel()
	got := uniqueRoles([]string{"zeta", "alpha", "zeta"})
	if len(got) != 2 || got[0] != "zeta" || got[1] != "alpha" {
		t.Errorf("got %v", got)
	}
	if got := uniqueRoles(nil); got == nil || len(got) != 0 {
		t.Errorf("nil roles should give an empty, non-nil slice, got %#v", got)
	}
}

func TestSameRoles(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		a, b []string
		want bool
	}{
		{[]string{"dev", "lead"}, []string{"lead", "dev"}, true},
		{[]string{"dev", "dev"}, []string{"dev"}, true},
		{nil, []string{}, true},
		{[]string{"dev"}, []string{"lead"}, false},
		{[]string{"dev"}, []string{"dev", "lead"}, false},
	} {
		if got := sameRoles(tc.a, tc.b); got != tc.want {
			t.Errorf("sameRoles(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// TestRequiresReplaceUnlessAdopting covers a membership that was not
// imported: changing or adding email replaces it. The framework's private
// state cannot be constructed outside it, so the imported case is covered by
// TestAccTeamMembership_import instead.
func TestRequiresReplaceUnlessAdopting(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var s resource.SchemaResponse
	NewMembershipResource().Schema(ctx, resource.SchemaRequest{}, &s)

	for _, tc := range []struct {
		name  string
		state types.String
		plan  types.String
	}{
		{name: "created by user_id, email added", state: types.StringNull(), plan: types.StringValue("a@example.com")},
		{name: "created by email, changed", state: types.StringValue("a@example.com"), plan: types.StringValue("b@example.com")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := planmodifier.StringRequest{
				Path:        path.Root("email"),
				StateValue:  tc.state,
				PlanValue:   tc.plan,
				ConfigValue: tc.plan,
				State:       tfsdk.State{Schema: s.Schema, Raw: objectWithEmail(t, s, tc.state)},
				Plan:        tfsdk.Plan{Schema: s.Schema, Raw: objectWithEmail(t, s, tc.plan)},
			}
			resp := &planmodifier.StringResponse{PlanValue: tc.plan}
			requiresReplaceUnlessAdopting().PlanModifyString(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if !resp.RequiresReplace {
				t.Error("expected a replacement")
			}
		})
	}
}

// objectWithEmail builds a resource object holding only an email, which is
// all the modifier's checks on the whole object need.
func objectWithEmail(t *testing.T, s resource.SchemaResponse, email types.String) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	objectType := s.Schema.Type().TerraformType(ctx)
	value, err := email.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	object, ok := objectType.(tftypes.Object)
	if !ok {
		t.Fatalf("schema type is %T, want an object", objectType)
	}
	attrs := map[string]tftypes.Value{}
	for name, attrType := range object.AttributeTypes {
		attrs[name] = tftypes.NewValue(attrType, nil)
	}
	attrs["email"] = value
	return tftypes.NewValue(objectType, attrs)
}
