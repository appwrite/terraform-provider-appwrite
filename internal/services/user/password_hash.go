package user

import (
	"context"
	"fmt"
	"strings"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/appwrite/sdk-for-go/v7/users"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
)

// A user can be created from a password another system already hashed, so it
// keeps the password it had there. Each algorithm has its own create route;
// Appwrite verifies the password against the hash at sign-in.
const (
	hashArgon2         = "argon2"
	hashBcrypt         = "bcrypt"
	hashMD5            = "md5"
	hashPHPass         = "phpass"
	hashScrypt         = "scrypt"
	hashScryptModified = "scryptModified"
	hashSHA            = "sha"
)

var hashAlgorithms = []string{hashArgon2, hashBcrypt, hashMD5, hashPHPass, hashScrypt, hashScryptModified, hashSHA}

// What the SHA route accepts as the SHA variant.
var shaVersions = []string{
	"sha1", "sha224", "sha256", "sha384", "sha512/224", "sha512/256", "sha512",
	"sha3-224", "sha3-256", "sha3-384", "sha3-512",
}

// The scrypt route's cost parameters, their limits and the defaults it
// documents. The SDK takes all four as required arguments, so a default left
// out of the configuration is filled in here.
const (
	minScryptCPU          = 2
	maxScryptCPU          = 65536
	defaultScryptCPU      = 8
	minScryptMemory       = 1
	maxScryptMemory       = 16
	defaultScryptMemory   = 14
	minScryptParallel     = 1
	maxScryptParallel     = 4
	defaultScryptParallel = 1
	minScryptLength       = 16
	maxScryptLength       = 128
	defaultScryptLength   = 64
	maxHashParamLength    = 128
	minHashLength         = 8
	maxHashLength         = 256
	passwordHashArgument  = "password_hash"
)

type passwordHashModel struct {
	Algorithm     types.String `tfsdk:"algorithm"`
	Hash          types.String `tfsdk:"hash"`
	SHAVersion    types.String `tfsdk:"sha_version"`
	Salt          types.String `tfsdk:"salt"`
	SaltSeparator types.String `tfsdk:"salt_separator"`
	SignerKey     types.String `tfsdk:"signer_key"`
	CPUCost       types.Int64  `tfsdk:"cpu_cost"`
	MemoryCost    types.Int64  `tfsdk:"memory_cost"`
	ParallelCost  types.Int64  `tfsdk:"parallel_cost"`
	Length        types.Int64  `tfsdk:"length"`
}

func passwordHashAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Description: "Creates the user with a password hashed by another system, so the user keeps the " +
			"password they had there; Appwrite checks it against the hash at sign-in. Requires email, and " +
			"conflicts with password and password_wo. Used only when the user is created, and stored in " +
			"Terraform state: Appwrite never returns the hash, and rehashes the password once the user " +
			"signs in. Removing it changes nothing, and setting it on an imported user only records it. " +
			common.ForcesReplacementNote,
		Optional:  true,
		Sensitive: true,
		PlanModifiers: []planmodifier.Object{
			requiresReplaceUnlessImported(),
		},
		Validators: []validator.Object{
			objectvalidator.ConflictsWith(path.MatchRoot("password"), path.MatchRoot("password_wo")),
			objectvalidator.AlsoRequires(path.MatchRoot("email")),
		},
		Attributes: map[string]schema.Attribute{
			"algorithm": schema.StringAttribute{
				Description: "The algorithm that produced hash: " + strings.Join(hashAlgorithms, ", ") + ".",
				Required:    true,
				Validators:  []validator.String{stringvalidator.OneOf(hashAlgorithms...)},
			},
			"hash": schema.StringAttribute{
				Description: fmt.Sprintf("The password hash, %d to %d characters, as the other system stored "+
					"it. An argon2, bcrypt or phpass hash carries its own parameters; sha and scrypt take theirs "+
					"from the settings below.", minHashLength, maxHashLength),
				Required:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthBetween(minHashLength, maxHashLength)},
			},
			"sha_version": schema.StringAttribute{
				Description: "The SHA variant for sha: " + strings.Join(shaVersions, ", ") + ". Appwrite's " +
					"default applies when unset. Only for sha.",
				Optional:   true,
				Validators: []validator.String{stringvalidator.OneOf(shaVersions...)},
			},
			"salt": schema.StringAttribute{
				Description: fmt.Sprintf("The salt the password was hashed with, up to %d characters. Required "+
					"for scrypt and scryptModified, and only for them.", maxHashParamLength),
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, maxHashParamLength)},
			},
			"salt_separator": schema.StringAttribute{
				Description: fmt.Sprintf("The salt separator, up to %d characters. Required for scryptModified, "+
					"and only for it.", maxHashParamLength),
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, maxHashParamLength)},
			},
			"signer_key": schema.StringAttribute{
				Description: fmt.Sprintf("The signer key, up to %d characters. Required for scryptModified, "+
					"and only for it.", maxHashParamLength),
				Optional:   true,
				Sensitive:  true,
				Validators: []validator.String{stringvalidator.LengthBetween(1, maxHashParamLength)},
			},
			"cpu_cost": schema.Int64Attribute{
				Description: fmt.Sprintf("The scrypt CPU cost, a power of two from %d to %d. Defaults to %d. "+
					"Only for scrypt.", minScryptCPU, maxScryptCPU, defaultScryptCPU),
				Optional:   true,
				Validators: []validator.Int64{int64validator.Between(minScryptCPU, maxScryptCPU)},
			},
			"memory_cost": schema.Int64Attribute{
				Description: fmt.Sprintf("The scrypt memory cost, from %d to %d. Defaults to %d. Only for scrypt.",
					minScryptMemory, maxScryptMemory, defaultScryptMemory),
				Optional:   true,
				Validators: []validator.Int64{int64validator.Between(minScryptMemory, maxScryptMemory)},
			},
			"parallel_cost": schema.Int64Attribute{
				Description: fmt.Sprintf("The scrypt parallelization cost, from %d to %d. Defaults to %d. Only "+
					"for scrypt.", minScryptParallel, maxScryptParallel, defaultScryptParallel),
				Optional:   true,
				Validators: []validator.Int64{int64validator.Between(minScryptParallel, maxScryptParallel)},
			},
			"length": schema.Int64Attribute{
				Description: fmt.Sprintf("The scrypt hash length, from %d to %d. Defaults to %d. Only for scrypt.",
					minScryptLength, maxScryptLength, defaultScryptLength),
				Optional:   true,
				Validators: []validator.Int64{int64validator.Between(minScryptLength, maxScryptLength)},
			},
		},
	}
}

// validatePasswordHash checks that password_hash carries the settings its
// algorithm needs and none of another's, which each route would otherwise
// reject, or for an optional setting quietly drop, mid-apply.
func validatePasswordHash(hash passwordHashModel) diag.Diagnostics {
	var diags diag.Diagnostics
	if hash.Algorithm.IsUnknown() || hash.Algorithm.IsNull() {
		return diags
	}
	algorithm := hash.Algorithm.ValueString()
	scrypt := algorithm == hashScrypt
	modified := algorithm == hashScryptModified

	fields := []struct {
		name     string
		value    attr.Value
		required bool
		allowed  bool
	}{
		{"sha_version", hash.SHAVersion, false, algorithm == hashSHA},
		{"salt", hash.Salt, scrypt || modified, scrypt || modified},
		{"salt_separator", hash.SaltSeparator, modified, modified},
		{"signer_key", hash.SignerKey, modified, modified},
		{"cpu_cost", hash.CPUCost, false, scrypt},
		{"memory_cost", hash.MemoryCost, false, scrypt},
		{"parallel_cost", hash.ParallelCost, false, scrypt},
		{"length", hash.Length, false, scrypt},
	}
	for _, field := range fields {
		// A value from another resource may not be known until apply, and
		// may turn out null. Only a value known now can be judged.
		if field.value.IsUnknown() {
			continue
		}
		at := path.Root(passwordHashArgument).AtName(field.name)
		switch {
		case field.required && field.value.IsNull():
			diags.AddAttributeError(at, "Missing required argument",
				fmt.Sprintf("password_hash with algorithm %s requires %s.", algorithm, field.name))
		case !field.allowed && !field.value.IsNull():
			diags.AddAttributeError(at, "Unsupported argument",
				fmt.Sprintf("%s is not used by algorithm %s. Remove it from password_hash.", field.name, algorithm))
		}
	}

	if scrypt && !hash.CPUCost.IsNull() && !hash.CPUCost.IsUnknown() {
		if cpu := hash.CPUCost.ValueInt64(); cpu&(cpu-1) != 0 {
			diags.AddAttributeError(path.Root(passwordHashArgument).AtName("cpu_cost"), "Invalid argument",
				fmt.Sprintf("cpu_cost must be a power of two, such as 8 or 16384, got %d.", cpu))
		}
	}
	return diags
}

// createUserFromHash sends the create for the hash's algorithm. Every route
// takes the email address and an optional name; none takes a phone number,
// which the caller sets afterwards.
func createUserFromHash(client *users.Users, userID, email, name string, hash passwordHashModel) (*models.User, error) {
	digest := hash.Hash.ValueString()
	withName := name != ""
	switch hash.Algorithm.ValueString() {
	case hashArgon2:
		var opts []users.CreateArgon2UserOption
		if withName {
			opts = append(opts, client.WithCreateArgon2UserName(name))
		}
		return client.CreateArgon2User(userID, email, digest, opts...)
	case hashBcrypt:
		var opts []users.CreateBcryptUserOption
		if withName {
			opts = append(opts, client.WithCreateBcryptUserName(name))
		}
		return client.CreateBcryptUser(userID, email, digest, opts...)
	case hashMD5:
		var opts []users.CreateMD5UserOption
		if withName {
			opts = append(opts, client.WithCreateMD5UserName(name))
		}
		return client.CreateMD5User(userID, email, digest, opts...)
	case hashPHPass:
		var opts []users.CreatePHPassUserOption
		if withName {
			opts = append(opts, client.WithCreatePHPassUserName(name))
		}
		return client.CreatePHPassUser(userID, email, digest, opts...)
	case hashSHA:
		var opts []users.CreateSHAUserOption
		if !hash.SHAVersion.IsNull() && !hash.SHAVersion.IsUnknown() {
			opts = append(opts, client.WithCreateSHAUserPasswordVersion(hash.SHAVersion.ValueString()))
		}
		if withName {
			opts = append(opts, client.WithCreateSHAUserName(name))
		}
		return client.CreateSHAUser(userID, email, digest, opts...)
	case hashScrypt:
		var opts []users.CreateScryptUserOption
		if withName {
			opts = append(opts, client.WithCreateScryptUserName(name))
		}
		return client.CreateScryptUser(userID, email, digest, hash.Salt.ValueString(),
			int64Or(hash.CPUCost, defaultScryptCPU), int64Or(hash.MemoryCost, defaultScryptMemory),
			int64Or(hash.ParallelCost, defaultScryptParallel), int64Or(hash.Length, defaultScryptLength), opts...)
	case hashScryptModified:
		var opts []users.CreateScryptModifiedUserOption
		if withName {
			opts = append(opts, client.WithCreateScryptModifiedUserName(name))
		}
		return client.CreateScryptModifiedUser(userID, email, digest, hash.Salt.ValueString(),
			hash.SaltSeparator.ValueString(), hash.SignerKey.ValueString(), opts...)
	default:
		return nil, fmt.Errorf("unsupported password hash algorithm %q", hash.Algorithm.ValueString())
	}
}

func int64Or(value types.Int64, fallback int) int {
	if value.IsNull() || value.IsUnknown() {
		return fallback
	}
	return int(value.ValueInt64())
}

// importedKey marks, in private state, a user that was imported rather than
// created by this resource.
const importedKey = "imported"

// requiresReplaceUnlessImported replaces the user when password_hash changes,
// except when it is removed or first set on an imported user.
//
// The hash is used only to create the user, and Appwrite never returns it, so
// an import leaves it null. Without the exception, a configuration that
// created the user from a hash would plan to replace the user it was just
// imported for. Removing it asks for nothing the user does not already have,
// and replacing a user deletes its sessions and memberships.
func requiresReplaceUnlessImported() planmodifier.Object {
	return objectplanmodifier.RequiresReplaceIf(
		func(ctx context.Context, req planmodifier.ObjectRequest, resp *objectplanmodifier.RequiresReplaceIfFuncResponse) {
			if req.PlanValue.IsNull() {
				return
			}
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
		"Changing this forces a new resource to be created, except when it is removed or first set on an imported user.",
		"Changing this forces a new resource to be created, except when it is removed or first set on an imported user.",
	)
}
