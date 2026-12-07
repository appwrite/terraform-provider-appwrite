package common_test

import (
	"context"
	"testing"

	"github.com/appwrite/terraform-provider-appwrite/internal/common"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestSameInstant(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a, b string
		want bool
	}{
		{"2030-01-01T00:00:00Z", "2030-01-01T00:00:00.000+00:00", true},
		{"2030-01-01T02:00:00+02:00", "2030-01-01T00:00:00.000+00:00", true},
		// Appwrite keeps milliseconds, so finer digits are dropped.
		{"2030-01-01T00:00:00.123456Z", "2030-01-01T00:00:00.123+00:00", true},
		{"2030-01-01T00:00:01Z", "2030-01-01T00:00:00.000+00:00", false},
		{"2030-01-01", "2030-01-01T00:00:00.000+00:00", false},
		{"", "", false},
	}
	for _, c := range cases {
		if got := common.SameInstant(c.a, c.b); got != c.want {
			t.Errorf("SameInstant(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestTimestampForState(t *testing.T) {
	t.Parallel()
	const server = "2030-01-01T00:00:00.000+00:00"

	if got := common.TimestampForState(types.StringValue("2030-01-01T00:00:00Z"), server); got.ValueString() != "2030-01-01T00:00:00Z" {
		t.Errorf("same instant: got %s, want the prior spelling kept", got)
	}
	if got := common.TimestampForState(types.StringValue("2031-01-01T00:00:00Z"), server); got.ValueString() != server {
		t.Errorf("drift: got %s, want the server's value", got)
	}
	if got := common.TimestampForState(types.StringNull(), server); got.ValueString() != server {
		t.Errorf("no prior value: got %s, want the server's value", got)
	}
	if got := common.TimestampForState(types.StringValue("2030-01-01T00:00:00Z"), ""); !got.IsNull() {
		t.Errorf("unset on the server: got %s, want null", got)
	}
}

func TestRFC3339Validator(t *testing.T) {
	t.Parallel()
	for value, wantErr := range map[string]bool{
		"2030-01-01T00:00:00Z":          false,
		"2030-01-01T00:00:00.000+02:00": false,
		"2030-01-01":                    true,
		"tomorrow":                      true,
	} {
		var resp validator.StringResponse
		common.RFC3339Validator().ValidateString(context.Background(), validator.StringRequest{
			Path:        path.Root("expire"),
			ConfigValue: types.StringValue(value),
		}, &resp)
		if resp.Diagnostics.HasError() != wantErr {
			t.Errorf("%q: error = %v, want %v", value, resp.Diagnostics.HasError(), wantErr)
		}
	}
}
