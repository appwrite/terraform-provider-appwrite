package common

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestCanonicalPrefs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, in, want string
	}{
		{name: "empty", in: `{}`, want: `{}`},
		{name: "keys sorted", in: `{"b":1,"a":2}`, want: `{"a":2,"b":1}`},
		{name: "nested keys sorted", in: `{"x":{"b":1,"a":[{"d":1,"c":2}]}}`, want: `{"x":{"a":[{"c":2,"d":1}],"b":1}}`},
		{name: "integral float becomes integer", in: `{"a":1.0,"b":-2.00,"c":1e3}`, want: `{"a":1,"b":-2,"c":1000}`},
		{name: "fraction kept", in: `{"a":1.5}`, want: `{"a":1.5}`},
		// 2^53 + 1 has no exact float64; going through float64 would store
		// ...992.
		{name: "large integer exact", in: `{"a":9007199254740993}`, want: `{"a":9007199254740993}`},
		// Beyond int64 the server stores a float, and both spellings must
		// compare equal.
		{name: "beyond int64", in: `{"a":12345678901234567890}`, want: `{"a":12345678901234567000}`},
		{name: "beyond int64 as server returns it", in: `{"a":1.2345678901234567e+19}`, want: `{"a":12345678901234567000}`},
		// jsonencode escapes <, > and & too, so its output is already
		// canonical.
		{name: "html escaped as jsonencode does", in: `{"a":"<b>&"}`, want: "{\"a\":\"\\u003cb\\u003e\\u0026\"}"},
		{name: "whitespace", in: " {\n \"a\" : null } ", want: `{"a":null}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := CanonicalPrefs(tc.in)
			if err != nil {
				t.Fatalf("CanonicalPrefs(%s): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("CanonicalPrefs(%s) = %s, want %s", tc.in, got, tc.want)
			}
		})
	}
}

func TestCanonicalPrefsRejects(t *testing.T) {
	t.Parallel()
	for _, in := range []string{``, `[]`, `[1]`, `"x"`, `1`, `true`, `null`, `{`, `{} {}`, `{"a":1}x`} {
		if got, err := CanonicalPrefs(in); err == nil {
			t.Errorf("CanonicalPrefs(%q) = %s, want an error", in, got)
		}
	}
}

func TestPrefsForState(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		prior  types.String
		actual string
		want   string
	}{
		{name: "no prior", prior: types.StringNull(), actual: `{"b":1,"a":2}`, want: `{"a":2,"b":1}`},
		{name: "unknown prior", prior: types.StringUnknown(), actual: `{}`, want: `{}`},
		// jsonencode's spelling is kept when it means the same object.
		{name: "prior spelling kept", prior: types.StringValue(`{"a":2.0, "b":1}`), actual: `{"b":1,"a":2}`, want: `{"a":2.0, "b":1}`},
		{name: "drift replaces prior", prior: types.StringValue(`{"a":1}`), actual: `{"a":2}`, want: `{"a":2}`},
		{name: "unparseable prior replaced", prior: types.StringValue(`nope`), actual: `{"a":2}`, want: `{"a":2}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := PrefsForState(tc.prior, tc.actual)
			if err != nil {
				t.Fatal(err)
			}
			if got.ValueString() != tc.want {
				t.Errorf("got %s, want %s", got.ValueString(), tc.want)
			}
		})
	}

	if _, err := PrefsForState(types.StringNull(), `[1]`); err == nil {
		t.Error("a non-object from the server should be an error")
	}
}

func TestRawPrefs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, body, want string
	}{
		{name: "object", body: `{"$id":"t","prefs":{"a":1}}`, want: `{"a":1}`},
		{name: "missing", body: `{"$id":"t"}`, want: `{}`},
		{name: "null", body: `{"prefs":null}`, want: `{}`},
		// PHP encodes an empty associative array as [].
		{name: "empty array", body: `{"prefs":[]}`, want: `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := RawPrefs(func(v interface{}) error { return json.Unmarshal([]byte(tc.body), v) })
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestPrefsValidator(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		value   types.String
		wantErr bool
	}{
		{value: types.StringNull()},
		{value: types.StringUnknown()},
		{value: types.StringValue(`{}`)},
		{value: types.StringValue(`{"a":[1,2]}`)},
		{value: types.StringValue(`[]`), wantErr: true},
		{value: types.StringValue(`"x"`), wantErr: true},
		{value: types.StringValue(`{`), wantErr: true},
	} {
		resp := &validator.StringResponse{}
		PrefsValidator{Subject: "team"}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("prefs"), ConfigValue: tc.value}, resp)
		if resp.Diagnostics.HasError() != tc.wantErr {
			t.Errorf("%s: error = %v, want %v (%v)", tc.value, resp.Diagnostics.HasError(), tc.wantErr, resp.Diagnostics)
		}
	}
}
