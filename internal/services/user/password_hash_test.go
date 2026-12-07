package user

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/appwrite/sdk-for-go/v7/appwrite"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// nullHash is a password_hash with only the algorithm and hash set.
func nullHash(algorithm string) passwordHashModel {
	return passwordHashModel{
		Algorithm:     types.StringValue(algorithm),
		Hash:          types.StringValue("$2y$10$abcdefghijklmnopqrstuv"),
		SHAVersion:    types.StringNull(),
		Salt:          types.StringNull(),
		SaltSeparator: types.StringNull(),
		SignerKey:     types.StringNull(),
		CPUCost:       types.Int64Null(),
		MemoryCost:    types.Int64Null(),
		ParallelCost:  types.Int64Null(),
		Length:        types.Int64Null(),
	}
}

func TestValidatePasswordHash(t *testing.T) {
	t.Parallel()
	s := types.StringValue
	i := types.Int64Value

	for name, tc := range map[string]struct {
		algorithm string
		edit      func(*passwordHashModel)
		// errors lists the nested attributes that must be reported.
		errors []string
	}{
		"bcrypt":               {algorithm: hashBcrypt},
		"argon2":               {algorithm: hashArgon2},
		"md5":                  {algorithm: hashMD5},
		"phpass":               {algorithm: hashPHPass},
		"sha":                  {algorithm: hashSHA},
		"sha with a version":   {algorithm: hashSHA, edit: func(h *passwordHashModel) { h.SHAVersion = s("sha256") }},
		"scrypt with defaults": {algorithm: hashScrypt, edit: func(h *passwordHashModel) { h.Salt = s("salt") }},
		"scrypt with costs": {algorithm: hashScrypt, edit: func(h *passwordHashModel) {
			h.Salt, h.CPUCost, h.MemoryCost, h.ParallelCost, h.Length = s("salt"), i(16384), i(8), i(2), i(32)
		}},
		"scrypt without a salt": {algorithm: hashScrypt, errors: []string{"salt"}},
		"scrypt with a CPU cost that is not a power of two": {algorithm: hashScrypt, edit: func(h *passwordHashModel) {
			h.Salt, h.CPUCost = s("salt"), i(10)
		}, errors: []string{"cpu_cost"}},
		"scryptModified": {algorithm: hashScryptModified, edit: func(h *passwordHashModel) {
			h.Salt, h.SaltSeparator, h.SignerKey = s("salt"), s("Bw=="), s("key")
		}},
		"scryptModified without its keys": {algorithm: hashScryptModified,
			errors: []string{"salt", "salt_separator", "signer_key"}},
		"scryptModified with a scrypt cost": {algorithm: hashScryptModified, edit: func(h *passwordHashModel) {
			h.Salt, h.SaltSeparator, h.SignerKey, h.CPUCost = s("salt"), s("Bw=="), s("key"), i(8)
		}, errors: []string{"cpu_cost"}},
		"bcrypt with settings it does not use": {algorithm: hashBcrypt, edit: func(h *passwordHashModel) {
			h.Salt, h.SHAVersion, h.Length = s("salt"), s("sha1"), i(64)
		}, errors: []string{"salt", "sha_version", "length"}},
		"scrypt with a salt unknown until apply": {algorithm: hashScrypt, edit: func(h *passwordHashModel) {
			h.Salt = types.StringUnknown()
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			hash := nullHash(tc.algorithm)
			if tc.edit != nil {
				tc.edit(&hash)
			}
			diags := validatePasswordHash(hash)

			var got []string
			for _, d := range diags {
				withPath, ok := d.(interface{ Path() path.Path })
				if !ok {
					t.Fatalf("diagnostic without a path: %s", d.Detail())
				}
				steps := withPath.Path().Steps()
				got = append(got, steps[len(steps)-1].String())
			}
			want := append([]string(nil), tc.errors...)
			sort.Strings(got)
			sort.Strings(want)
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("errors on %v, want %v (%v)", got, tc.errors, diags)
			}
		})
	}
}

// TestCreateUserFromHashRoutes sends the create for every algorithm and
// checks the route and the exact body that reach the server.
func TestCreateUserFromHashRoutes(t *testing.T) {
	t.Parallel()
	s := types.StringValue

	for _, tc := range []struct {
		algorithm string
		edit      func(*passwordHashModel)
		route     string
		extra     map[string]any
	}{
		{algorithm: hashArgon2, route: "/v1/users/argon2"},
		{algorithm: hashBcrypt, route: "/v1/users/bcrypt"},
		{algorithm: hashMD5, route: "/v1/users/md5"},
		{algorithm: hashPHPass, route: "/v1/users/phpass"},
		{algorithm: hashSHA, route: "/v1/users/sha"},
		{algorithm: hashSHA, route: "/v1/users/sha",
			edit:  func(h *passwordHashModel) { h.SHAVersion = s("sha512") },
			extra: map[string]any{"passwordVersion": "sha512"}},
		{algorithm: hashScrypt, route: "/v1/users/scrypt",
			edit: func(h *passwordHashModel) { h.Salt = s("salt") },
			// The SDK takes every cost as required; unset ones go out as
			// the defaults the route documents.
			extra: map[string]any{"passwordSalt": "salt", "passwordCpu": float64(8), "passwordMemory": float64(14),
				"passwordParallel": float64(1), "passwordLength": float64(64)}},
		{algorithm: hashScryptModified, route: "/v1/users/scrypt-modified",
			edit: func(h *passwordHashModel) { h.Salt, h.SaltSeparator, h.SignerKey = s("salt"), s("Bw=="), s("key") },
			extra: map[string]any{"passwordSalt": "salt", "passwordSaltSeparator": "Bw==",
				"passwordSignerKey": "key"}},
	} {
		t.Run(tc.route+" "+tc.algorithm, func(t *testing.T) {
			t.Parallel()
			var method, gotPath string
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				method, gotPath = r.Method, r.URL.Path
				_ = json.NewDecoder(r.Body).Decode(&body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_ = json.NewEncoder(w).Encode(map[string]any{"$id": "user-id"})
			}))
			t.Cleanup(server.Close)
			client := appwrite.NewUsers(appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("p")))

			hash := nullHash(tc.algorithm)
			if tc.edit != nil {
				tc.edit(&hash)
			}
			if _, err := createUserFromHash(client, "user-id", "user@example.com", "User", hash); err != nil {
				t.Fatalf("create: %v", err)
			}

			want := map[string]any{"userId": "user-id", "email": "user@example.com",
				"password": hash.Hash.ValueString(), "name": "User"}
			for k, v := range tc.extra {
				want[k] = v
			}
			if method != http.MethodPost || gotPath != tc.route {
				t.Errorf("got %s %s, want POST %s", method, gotPath, tc.route)
			}
			if !reflect.DeepEqual(body, want) {
				t.Errorf("body = %v, want %v", body, want)
			}
		})
	}
}

func TestCreateUserFromHashOmitsAnEmptyName(t *testing.T) {
	t.Parallel()
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"$id": "user-id"})
	}))
	t.Cleanup(server.Close)
	client := appwrite.NewUsers(appwrite.NewClient(appwrite.WithEndpoint(server.URL+"/v1"), appwrite.WithProject("p")))

	if _, err := createUserFromHash(client, "user-id", "user@example.com", "", nullHash(hashBcrypt)); err != nil {
		t.Fatal(err)
	}
	if _, sent := body["name"]; sent {
		t.Errorf("sent a name for a user without one: %v", body)
	}
}

// TestRequiresReplaceUnlessImported checks when a change to password_hash
// replaces the user. The exception for an imported user needs private state,
// which only the framework can build, so the acceptance tests cover it.
func TestRequiresReplaceUnlessImported(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	var s resource.SchemaResponse
	NewUserResource().Schema(ctx, resource.SchemaRequest{}, &s)

	objectType, ok := passwordHashAttribute().GetType().(basetypes.ObjectType)
	if !ok {
		t.Fatal("password_hash is not an object")
	}
	hashValue := func(digest string) types.Object {
		values := map[string]attr.Value{}
		for name, attrType := range objectType.AttrTypes {
			switch attrType {
			case types.StringType:
				values[name] = types.StringNull()
			default:
				values[name] = types.Int64Null()
			}
		}
		values["algorithm"] = types.StringValue(hashBcrypt)
		values["hash"] = types.StringValue(digest)
		object, diags := types.ObjectValue(objectType.AttrTypes, values)
		if diags.HasError() {
			t.Fatal(diags)
		}
		return object
	}
	null := types.ObjectNull(objectType.AttrTypes)

	for _, tc := range []struct {
		name        string
		state, plan types.Object
		replace     bool
	}{
		{name: "changed", state: hashValue("$2y$10$aaaaaaaa"), plan: hashValue("$2y$10$bbbbbbbb"), replace: true},
		{name: "added to a user created without one", state: null, plan: hashValue("$2y$10$aaaaaaaa"), replace: true},
		{name: "removed", state: hashValue("$2y$10$aaaaaaaa"), plan: null},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := planmodifier.ObjectRequest{
				Path:        path.Root(passwordHashArgument),
				StateValue:  tc.state,
				PlanValue:   tc.plan,
				ConfigValue: tc.plan,
				State:       tfsdk.State{Schema: s.Schema, Raw: userObject(t, s, tc.state)},
				Plan:        tfsdk.Plan{Schema: s.Schema, Raw: userObject(t, s, tc.plan)},
			}
			resp := &planmodifier.ObjectResponse{PlanValue: tc.plan}
			requiresReplaceUnlessImported().PlanModifyObject(ctx, req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatal(resp.Diagnostics)
			}
			if resp.RequiresReplace != tc.replace {
				t.Errorf("RequiresReplace = %v, want %v", resp.RequiresReplace, tc.replace)
			}
		})
	}
}

// userObject builds a resource object holding only a password_hash, which is
// all the modifier's checks on the whole object need.
func userObject(t *testing.T, s resource.SchemaResponse, hash types.Object) tftypes.Value {
	t.Helper()
	ctx := context.Background()
	objectType, ok := s.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatal("schema type is not an object")
	}
	value, err := hash.ToTerraformValue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	attrs := map[string]tftypes.Value{}
	for name, attrType := range objectType.AttributeTypes {
		attrs[name] = tftypes.NewValue(attrType, nil)
	}
	attrs[passwordHashArgument] = value
	return tftypes.NewValue(objectType, attrs)
}
