package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestCheckDetails(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{
		`[]`,
		`[{"type":"project"}]`,
		`[{"type":"project","identifiers":["*"]},{"type":"custom","n":1}]`,
	} {
		if err := checkDetails(ok); err != nil {
			t.Errorf("checkDetails(%s): %v", ok, err)
		}
	}
	for _, bad := range []string{
		``, `null`, `{}`, `{"type":"project"}`, `"x"`, `[1]`, `[null]`,
		`[{}]`, `[{"type":""}]`, `[{"type":1}]`, `[{"type":"a"}] x`,
		`[{"type":"` + strings.Repeat("a", maxDetailsLength) + `"}]`,
	} {
		if err := checkDetails(bad); err == nil {
			t.Errorf("checkDetails(%.40s) passed, want an error", bad)
		}
	}
}

// TestDetailsForState checks how the details the server returns are stored:
// the configured spelling survives when the entries are equal, none at all
// read as null so an omitted argument shows no diff, and real drift is
// stored canonically.
func TestDetailsForState(t *testing.T) {
	t.Parallel()

	configured := `[ { "type": "project", "identifiers": ["*"], "n": 1.0 } ]`
	for _, tc := range []struct {
		name  string
		prior types.String
		raw   string
		want  types.String
	}{
		{name: "none omitted", prior: types.StringNull(), raw: `[]`, want: types.StringNull()},
		{name: "missing field", prior: types.StringNull(), raw: ``, want: types.StringNull()},
		{name: "null field", prior: types.StringNull(), raw: `null`, want: types.StringNull()},
		{name: "none configured as []", prior: types.StringValue(`[]`), raw: `[]`, want: types.StringValue(`[]`)},
		{name: "spelling kept", prior: types.StringValue(configured), raw: `[{"identifiers":["*"],"n":1,"type":"project"}]`, want: types.StringValue(configured)},
		{name: "imported", prior: types.StringNull(), raw: `[{"type":"project","identifiers":["a"]}]`, want: types.StringValue(`[{"identifiers":["a"],"type":"project"}]`)},
		{name: "drift", prior: types.StringValue(configured), raw: `[{"type":"project","identifiers":["b"]}]`, want: types.StringValue(`[{"identifiers":["b"],"type":"project"}]`)},
		{name: "removed elsewhere", prior: types.StringValue(configured), raw: `[]`, want: types.StringNull()},
		{name: "large integer exact", prior: types.StringNull(), raw: `[{"type":"t","id":9007199254740993}]`, want: types.StringValue(`[{"id":9007199254740993,"type":"t"}]`)},
	} {
		got, err := detailsForState(tc.prior, json.RawMessage(tc.raw))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !got.Equal(tc.want) {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}

	if _, err := detailsForState(types.StringNull(), json.RawMessage(`{"type":"x"}`)); err == nil {
		t.Error("an object read back as details passed, want an error")
	}
}

// TestDetailsToSend checks that details removed from the configuration are
// cleared: the update route keeps the current ones when it is sent none.
func TestDetailsToSend(t *testing.T) {
	t.Parallel()

	if got := detailsToSend(types.StringNull()); got != `[]` {
		t.Errorf("null details sent as %q, want []", got)
	}
	if got := detailsToSend(types.StringValue(`[{"type":"a"}]`)); got != `[{"type":"a"}]` {
		t.Errorf("configured details sent as %q", got)
	}
}
