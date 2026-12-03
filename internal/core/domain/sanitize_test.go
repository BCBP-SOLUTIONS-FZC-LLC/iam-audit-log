package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStripNULJSON_Shapes(t *testing.T) {
	tests := []struct {
		name        string
		in          string
		wantChanged bool
		want        string
	}{
		{"clean object untouched", `{"a":"b","n":[1,"x"]}`, false, `{"a":"b","n":[1,"x"]}`},
		{"NUL in key renamed", `{"k\u0000ey":"v"}`, true, `{"key":"v"}`},
		{"NUL in key keeps nested sanitized value", `{"k\u0000":"v\u0000"}`, true, `{"k":"v"}`},
		{"nested array of objects", `{"a":[{"b":"c\u0000d"},["e\u0000"]]}`, true, `{"a":[{"b":"cd"},["e"]]}`},
		{"NUL in nested key inside array", `[{"x\u0000":1}]`, true, `[{"x":1}]`},
		{"number and null pass through", `{"a":1,"b":null,"c":true}`, false, `{"a":1,"b":null,"c":true}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var v any
			if err := json.Unmarshal([]byte(tc.in), &v); err != nil {
				t.Fatal(err)
			}
			got, changed := stripNULJSON(v)
			if changed != tc.wantChanged {
				t.Fatalf("changed = %v, want %v", changed, tc.wantChanged)
			}
			b, _ := json.Marshal(got)
			if string(b) != tc.want {
				t.Errorf("got %s, want %s", b, tc.want)
			}
		})
	}
}

func TestSanitizeRawPayload(t *testing.T) {
	t.Run("no escaped NUL returns raw as is", func(t *testing.T) {
		raw := json.RawMessage(`{"a":"b"}`)
		dirty := false
		if got := sanitizeRawPayload(raw, map[string]any{"a": "b"}, true, &dirty); string(got) != string(raw) || dirty {
			t.Errorf("got %s dirty=%v", got, dirty)
		}
	})
	t.Run("object re-encoded from sanitized decoded form", func(t *testing.T) {
		raw := json.RawMessage(`{"a":"b\u0000"}`)
		dirty := false
		got := sanitizeRawPayload(raw, map[string]any{"a": "b"}, true, &dirty)
		if string(got) != `{"a":"b"}` {
			t.Errorf("got %s", got)
		}
	})
	t.Run("non-object array is re-decoded and marked dirty", func(t *testing.T) {
		dirty := false
		got := sanitizeRawPayload(json.RawMessage(`["a\u0000",{"k\u0000":"v"}]`), nil, false, &dirty)
		if string(got) != `["a",{"k":"v"}]` || !dirty {
			t.Errorf("got %s dirty=%v", got, dirty)
		}
	})
	t.Run("non-object invalid JSON returned untouched", func(t *testing.T) {
		raw := json.RawMessage(`not json \u0000`)
		dirty := false
		if got := sanitizeRawPayload(raw, nil, false, &dirty); string(got) != string(raw) || dirty {
			t.Errorf("got %s dirty=%v", got, dirty)
		}
	})
	t.Run("non-object with escaped NUL text but nothing to strip stays clean", func(t *testing.T) {
		// the literal backslash-u sequence is data, not a NUL
		raw := json.RawMessage(`"\\u0000"`)
		dirty := false
		if got := sanitizeRawPayload(raw, nil, false, &dirty); string(got) != string(raw) || dirty {
			t.Errorf("got %s dirty=%v", got, dirty)
		}
	})
}

func TestBuildBusEntry_NULKeysAndArrayPayload(t *testing.T) {
	t.Run("NUL in object key is stripped and marked", func(t *testing.T) {
		e, _, err := BuildBusEntry(ev(TopicUser, "UserUpdated", "iam-system", `{"user_id":"`+uid+`","k\u0000ey":"v"}`), 8192, t0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(e.Metadata), `\u0000`) {
			t.Errorf("metadata still has NUL: %s", e.Metadata)
		}
		if m := meta(t, e); m[MarkerSanitized] != true {
			t.Errorf("missing %s marker: %v", MarkerSanitized, m)
		}
	})
	t.Run("array payload with NUL is stored sanitized", func(t *testing.T) {
		e, _, err := BuildBusEntry(ev(TopicUser, "UserUpdated", "iam-system", `["a\u0000"]`), 8192, t0)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(e.Metadata), `\u0000`) {
			t.Errorf("metadata still has NUL: %s", e.Metadata)
		}
		if m := meta(t, e); m[MarkerSanitized] != true {
			t.Errorf("missing %s marker: %v", MarkerSanitized, m)
		}
	})
}

func TestSanitizeText_TruncatesOnRuneBoundary(t *testing.T) {
	tests := []struct {
		name, in string
		limit    int
		want     string
		changed  bool
	}{
		{"within limit", "abc", 5, "abc", false},
		{"cut mid-rune backs off", "aéé", 2, "a", true},
		{"cut on boundary", "aéé", 3, "aé", true},
		{"NUL then cut", "a\x00bcd", 2, "ab", true},
		{"all runes too wide", "ééé", 1, "", true},
	}
	for _, tc := range tests {
		got, changed := sanitizeText(tc.in, tc.limit)
		if got != tc.want || changed != tc.changed {
			t.Errorf("%s: got %q,%v want %q,%v", tc.name, got, changed, tc.want, tc.changed)
		}
	}
}
