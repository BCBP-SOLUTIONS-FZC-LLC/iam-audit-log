package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A producer cannot mark its own row as already redacted, and large integers
// keep their exact value.
func TestNormalizeMetadata_ReservedKeysAndNumbers(t *testing.T) {
	for _, in := range []string{
		`{"_redacted":true,"n":9007199254740993}`,
		`{"\u005fredacted":true,"n":9007199254740993}`,
	} {
		out, err := NormalizeMetadata([]byte(in), 1024)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(out), "_redacted") || !strings.Contains(string(out), "9007199254740993") {
			t.Errorf("%s -> %s", in, out)
		}
	}
	// A rewrite must not HTML-escape and so grow the payload past the cap.
	out, err := NormalizeMetadata([]byte(`{"u":"a&b<c>","e":"\u00e9"}`), 1024)
	if err != nil || !strings.Contains(string(out), "a&b<c>") {
		t.Errorf("escaped: %s %v", out, err)
	}
	if _, err := NormalizeMetadata([]byte("{\"a\":\"\xff\"}"), 1024); err == nil {
		t.Error("invalid UTF-8 must be rejected")
	}
}

func TestSameDirectWrite(t *testing.T) {
	a := AuditEntry{SourceService: "s", EntryType: "t", Target: &TargetRef{Type: "user", ID: "A"}}
	b := a
	b.Target = &TargetRef{Type: "user", ID: "a"}
	if !SameDirectWrite(a, b) {
		t.Error("same entry")
	}
	for _, c := range []AuditEntry{
		{SourceService: "x", EntryType: "t", Target: a.Target},
		{SourceService: "s", EntryType: "x", Target: a.Target},
		{SourceService: "s", EntryType: "t"},
		{SourceService: "s", EntryType: "t", Target: &TargetRef{Type: "user", ID: "b"}},
	} {
		if SameDirectWrite(a, c) {
			t.Errorf("%+v must differ", c)
		}
	}
}

func TestOccurredAtInTheFuture(t *testing.T) {
	future := time.Now().Add(48 * time.Hour)
	_, err := BuildDirectWriteEntry(DirectWriteCommand{
		IdempotencyKey: "k", TenantID: "11111111-1111-4111-8111-111111111111",
		EntryType: "config.tenant_setting.changed", Action: "a", SourceService: "s",
		SourceEventType: "t", OccurredAt: future,
	}, 1024)
	if err == nil || !strings.Contains(err.Error(), "future") {
		t.Errorf("direct-write: %v", err)
	}

	now := time.Now().UTC()
	e, _, err := BuildBusEntry(BusEvent{
		ID: "e1", TenantID: "11111111-1111-4111-8111-111111111111", Topic: "iam.user.events",
		Type: "UserUpdated", Time: future, Payload: []byte(`{"_redacted":true,"n":9007199254740993}`),
	}, 1024, now)
	if err != nil {
		t.Fatal(err)
	}
	meta := string(e.Metadata)
	if !e.OccurredAt.Equal(now) || !strings.Contains(meta, MarkerOccurredAtFuture) {
		t.Errorf("bus: occurred_at %v metadata %s", e.OccurredAt, meta)
	}
	if strings.Contains(meta, `"_redacted"`) || !strings.Contains(meta, "9007199254740993") {
		t.Errorf("bus metadata: %s", meta)
	}
}

func TestQueryFilter_EntryTypeCap(t *testing.T) {
	f := QueryFilter{EntryTypes: make([]string, MaxFilterEntryTypes+1)}
	if err := f.Validate(); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("err = %v", err)
	}
}

func TestNormalizeMetadata_BadEscape(t *testing.T) {
	// Valid JSON with an escape, but not an object once decoded.
	if _, err := NormalizeMetadata([]byte(`{"a":"\u00e9"} x`), 1024); err == nil {
		t.Error("trailing data must be rejected")
	}
}

// A number Postgres would expand past the size cap is refused on direct-write
// and kept as text on the bus.
func TestMetadataHugeExponent(t *testing.T) {
	for _, raw := range []string{`{"a":1E700}`, `{"a":[{"b":1e-999}]}`, `{"a":1e99999999999999999999}`} {
		if _, err := NormalizeMetadata(json.RawMessage(raw), 4096); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
	for _, raw := range []string{`{"a":1e+21,"b":1e-007}`, `{"a":"1E700"}`} {
		if out, err := NormalizeMetadata(json.RawMessage(raw), 4096); err != nil || string(out) != raw {
			t.Errorf("%s: out=%s err=%v", raw, out, err)
		}
	}
	now := time.Now().UTC()
	e, _, err := BuildBusEntry(BusEvent{ID: "e1", Type: "UserUpdated", Topic: TopicUser,
		TenantID: "11111111-1111-1111-1111-111111111111", Time: now,
		Payload: json.RawMessage(`{"n":1E700}`)}, 4096, now)
	if err != nil || !strings.Contains(string(e.Metadata), `"1E700"`) {
		t.Errorf("metadata=%s err=%v", e.Metadata, err)
	}
	for _, payload := range []string{`1E200`, `[1E700]`} {
		e, _, err = BuildBusEntry(BusEvent{ID: "e2", Type: "UserUpdated", Topic: TopicUser,
			TenantID: "11111111-1111-1111-1111-111111111111", Time: now, Payload: json.RawMessage(payload)}, 4096, now)
		if err != nil || !strings.Contains(string(e.Metadata), `"1E`) {
			t.Errorf("%s: metadata=%s err=%v", payload, e.Metadata, err)
		}
	}
}
