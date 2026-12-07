package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// Preferences are a free-form JSON object Appwrite keeps on teams and users,
// written with jsonencode and compared in a canonical form so that spelling
// is not drift.

// EmptyPrefs is how a team or user with no preferences reads back, and the
// value every new one starts with.
const EmptyPrefs = "{}"

// CanonicalPrefs re-encodes a JSON object so that two spellings of the same
// preferences compare equal.
//
// Appwrite keeps keys in the order they were sent, while jsonencode sorts them,
// and the server's PHP decoder turns 1.0 into 1 and an integer beyond int64
// into a float. Comparing raw strings would report each of those as drift.
// Re-encoding sorts keys, and numbers are reduced to the form the server
// stores: an integer when the value is integral and fits in int64, a float
// otherwise. An integer that fits keeps its exact digits rather than passing
// through float64, which would round anything beyond 2^53.
func CanonicalPrefs(raw string) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(raw)))
	decoder.UseNumber()
	var value interface{}
	if err := decoder.Decode(&value); err != nil {
		return "", err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return "", errors.New("unexpected data after the JSON object")
	}
	if _, ok := value.(map[string]interface{}); !ok {
		return "", fmt.Errorf("got %s", jsonKind(value))
	}
	encoded, err := json.Marshal(canonicalNumbers(value))
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func jsonKind(value interface{}) string {
	switch value.(type) {
	case []interface{}:
		return "an array"
	case string:
		return "a string"
	case json.Number:
		return "a number"
	case bool:
		return "a boolean"
	default:
		return "null"
	}
}

func canonicalNumbers(value interface{}) interface{} {
	switch v := value.(type) {
	case json.Number:
		if _, err := v.Int64(); err == nil {
			return v
		}
		f, err := v.Float64()
		if err != nil {
			return v
		}
		if f == math.Trunc(f) && f >= math.MinInt64 && f < math.MaxInt64 {
			return json.Number(strconv.FormatInt(int64(f), 10))
		}
		return f
	case map[string]interface{}:
		for key, element := range v {
			v[key] = canonicalNumbers(element)
		}
	case []interface{}:
		for i, element := range v {
			v[i] = canonicalNumbers(element)
		}
	}
	return value
}

// PrefsEqual reports whether two JSON objects hold the same preferences. A
// value that does not parse is equal to nothing.
func PrefsEqual(a, b string) bool {
	ca, err := CanonicalPrefs(a)
	if err != nil {
		return false
	}
	cb, err := CanonicalPrefs(b)
	if err != nil {
		return false
	}
	return ca == cb
}

// PrefsForState chooses what to store for the preferences the server returned.
//
// The prior value is kept when it holds the same preferences, so the spelling
// the configuration used -- jsonencode's key order, 1.0 for 1 -- is not
// reported as a change. Anything else is real drift and is stored in canonical
// form.
func PrefsForState(prior types.String, actual string) (types.String, error) {
	canonical, err := CanonicalPrefs(actual)
	if err != nil {
		return types.StringNull(), fmt.Errorf("decoding preferences: %w", err)
	}
	if !prior.IsNull() && !prior.IsUnknown() && PrefsEqual(prior.ValueString(), canonical) {
		return prior, nil
	}
	return types.StringValue(canonical), nil
}

// RawPrefs extracts the prefs object from a team or user response. The SDK
// models it as a nested struct whose Decode refuses to run, so it has to be
// read out of the whole response instead.
func RawPrefs(decode func(interface{}) error) (string, error) {
	var body struct {
		Prefs json.RawMessage `json:"prefs"`
	}
	if err := decode(&body); err != nil {
		return "", fmt.Errorf("decoding response: %w", err)
	}
	// Older servers may omit the field; no preferences read the same either
	// way. PHP encodes an empty associative array as [].
	if len(body.Prefs) == 0 || string(body.Prefs) == "null" || string(body.Prefs) == "[]" {
		return EmptyPrefs, nil
	}
	return string(body.Prefs), nil
}

// PrefsValidator rejects a prefs value that is not a JSON object at plan time,
// which the server would otherwise refuse only once the resource exists.
// Subject names whose preferences they are, such as "team".
type PrefsValidator struct {
	Subject string
}

func (PrefsValidator) Description(context.Context) string {
	return "value must be a JSON object"
}

func (v PrefsValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v PrefsValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := CanonicalPrefs(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Invalid %s preferences", v.Subject),
			fmt.Sprintf("prefs must be a JSON object, such as the output of jsonencode({...}), but %s.", err))
	}
}

var _ validator.String = PrefsValidator{}
