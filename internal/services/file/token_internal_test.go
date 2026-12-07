package file

import (
	"testing"

	"github.com/appwrite/sdk-for-go/v7/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSplitFileResourceID(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		bucket, file string
		ok           bool
	}{
		"bucket:file":  {"bucket", "file", true},
		"bucket:":      {"", "", false},
		":file":        {"", "", false},
		"bucket":       {"", "", false},
		"":             {"", "", false},
		"bucket:fi:le": {"bucket", "fi:le", true},
	}
	for input, want := range cases {
		bucket, file, ok := splitFileResourceID(input)
		if bucket != want.bucket || file != want.file || ok != want.ok {
			t.Errorf("splitFileResourceID(%q) = %q, %q, %v; want %q, %q, %v", input, bucket, file, ok, want.bucket, want.file, want.ok)
		}
	}
}

func TestMapTokenToState(t *testing.T) {
	t.Parallel()
	token := &models.ResourceToken{
		Id:           "token-id",
		ResourceId:   "bucket-id:file-id",
		ResourceType: "files",
		Expire:       "2030-01-01T00:00:00.000+00:00",
		Secret:       "jwt",
		CreatedAt:    "2026-01-01T00:00:00.000+00:00",
	}

	// The configured spelling of the same instant stays, so it is no diff.
	model := tokenResourceModel{Expire: types.StringValue("2030-01-01T02:00:00+02:00")}
	if diags := mapTokenToState(token, &model); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if model.Expire.ValueString() != "2030-01-01T02:00:00+02:00" {
		t.Errorf("expire = %s, want the configured spelling kept", model.Expire)
	}
	if model.BucketID.ValueString() != "bucket-id" || model.FileID.ValueString() != "file-id" {
		t.Errorf("bucket_id, file_id = %s, %s; want bucket-id, file-id", model.BucketID, model.FileID)
	}
	if model.AccessedAt.ValueString() != "" || model.AccessedAt.IsNull() {
		t.Errorf("accessed_at = %s, want an empty string", model.AccessedAt)
	}

	// A token with no expiry reads back as an empty string, stored as null.
	token.Expire = ""
	if diags := mapTokenToState(token, &model); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if !model.Expire.IsNull() {
		t.Errorf("expire = %s, want null", model.Expire)
	}

	token.ResourceId = "not-a-file"
	if diags := mapTokenToState(token, &model); !diags.HasError() {
		t.Error("a token that is not for a file should be refused")
	}
}
