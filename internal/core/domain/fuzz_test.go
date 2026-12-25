package domain

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
	"unicode/utf8"
)

// Both ingest paths take metadata from another service: whatever it is, what
// gets stored must be a valid UTF-8 JSON object within the limit.
func FuzzNormalizeMetadata(f *testing.F) {
	for _, s := range []string{``, `null`, `{}`, `[]`, `{"a":1}`, `{"_redacted":true}`, `{"n":9007199254740993}`,
		`{"s":"<&>"}`, `{"a":1}{"b":2}`, `{"a":"` + "\xff" + `"}`, `{"a":"\u0000"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, raw []byte) {
		out, err := NormalizeMetadata(raw, 4096)
		if err != nil || out == nil {
			return
		}
		var m map[string]any
		if !utf8.Valid(out) || !json.Valid(out) || decodeNumbers(out, &m) != nil {
			t.Fatalf("stored metadata is not a UTF-8 JSON object: %q from %q", out, raw)
		}
		if _, huge := quoteHugeNumbers(m); huge {
			t.Fatalf("huge number stored: %q", out)
		}
		for _, k := range reservedMetadataKeys {
			if _, ok := m[k]; ok {
				t.Fatalf("reserved key %s survived: %q", k, out)
			}
		}
		if bytes.Contains(out, []byte{0}) {
			t.Fatalf("NUL survived: %q", out)
		}
	})
}

// A bus payload is never dropped for its content, and never produces a row
// dated further ahead than the clock skew.
func FuzzBuildBusEntry(f *testing.F) {
	for _, s := range []string{`{}`, `null`, `[1]`, `{"user_id":"x","ip_address":"not-an-ip"}`, `{"_redacted":true}`, `{"a":"\u0000"}`, `{"a":[1E700,1e-999]}`} {
		f.Add("UserUpdated", "iam-system", []byte(s), int64(0))
	}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	f.Fuzz(func(t *testing.T, eventType, actor string, payload []byte, offset int64) {
		ev := BusEvent{ID: "e1", Type: eventType, Source: "s", Topic: TopicUser, Actor: actor,
			TenantID: "11111111-1111-1111-1111-111111111111", Payload: payload,
			Time: now.Add(time.Duration(offset))}
		entry, _, err := BuildBusEntry(ev, 4096, now)
		if err != nil {
			t.Fatalf("a well-addressed event was refused: %v", err)
		}
		if entry.OccurredAt.After(now.Add(MaxClockSkew)) {
			t.Fatalf("occurred_at %s is beyond the skew", entry.OccurredAt)
		}
		var m map[string]any
		if !json.Valid(entry.Metadata) || decodeNumbers(entry.Metadata, &m) != nil {
			t.Fatalf("metadata %q", entry.Metadata)
		}
		if _, huge := quoteHugeNumbers(m); huge {
			t.Fatalf("huge number stored: %q", entry.Metadata)
		}
	})
}
