package common

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Appwrite stores datetimes in UTC at millisecond precision and returns them
// as 2030-01-01T00:00:00.000+00:00, whatever form they were sent in. A
// configuration that wrote 2030-01-01T00:00:00Z, or the same moment in another
// offset, names the same instant in a different spelling, and storing the
// server's spelling would show as a change on every plan.

// TimestampForState chooses what to store for a datetime argument the server
// returned. The prior value is kept when it names the same instant, so the
// configuration's spelling stays in state; anything else is real drift and is
// stored as the server wrote it. An empty server value, which Appwrite returns
// for a datetime that is not set, is stored as null.
func TimestampForState(prior types.String, actual string) types.String {
	if actual == "" {
		return types.StringNull()
	}
	if !prior.IsNull() && !prior.IsUnknown() && SameInstant(prior.ValueString(), actual) {
		return prior
	}
	return types.StringValue(actual)
}

// SameInstant reports whether two RFC 3339 timestamps name the same instant
// to the millisecond, the precision Appwrite keeps. A value that does not
// parse is the same instant as nothing.
func SameInstant(a, b string) bool {
	ta, err := time.Parse(time.RFC3339Nano, a)
	if err != nil {
		return false
	}
	tb, err := time.Parse(time.RFC3339Nano, b)
	if err != nil {
		return false
	}
	return ta.Truncate(time.Millisecond).Equal(tb.Truncate(time.Millisecond))
}

// RFC3339Validator rejects a timestamp that is not RFC 3339 at plan time.
// Appwrite accepts looser forms, but only RFC 3339 can be compared with what
// it returns without guessing at a time zone.
func RFC3339Validator() validator.String {
	return rfc3339Validator{}
}

type rfc3339Validator struct{}

func (rfc3339Validator) Description(context.Context) string {
	return "value must be an RFC 3339 timestamp, such as 2030-01-01T00:00:00Z"
}

func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (rfc3339Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := time.Parse(time.RFC3339Nano, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid timestamp",
			fmt.Sprintf("Expected an RFC 3339 timestamp, such as 2030-01-01T00:00:00Z, got %q.", req.ConfigValue.ValueString()))
	}
}
