package domain

import (
	"bytes"
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// IngestMode is how an entry reached the sink; it never changes the record
// shape (AL-INV-2).
type IngestMode string

// IngestMode values — the audit_ingest_mode enum.
const (
	IngestBus         IngestMode = "bus"
	IngestDirectWrite IngestMode = "direct_write"
)

// ConsumerDirectWrite is the processed_events.consumer discriminator for
// AL-5/AL-6 (LLD §7.5, §25).
const ConsumerDirectWrite = "direct_write"

// TargetRef is what was acted on (nil for tenant-wide actions).
type TargetRef struct {
	Type string
	ID   string
}

// AuditEntry is one audit_events row (LLD §4.2) — the single shape every
// transport produces (AL-INV-2).
type AuditEntry struct {
	ID              string // UUIDv7
	OccurredAt      time.Time
	RecordedAt      time.Time // set by the store
	TenantID        string
	EntryType       string
	Action          string
	Actor           ActorRef
	Target          *TargetRef
	SourceService   string
	SourceTopic     string // "" for direct_write (stored NULL)
	SourceEventType string // producer's verbatim type (AL-INV-5)
	SourceEventID   string // envelope id or idempotency key (AL-INV-4/5)
	RetentionTier   RetentionTier
	IngestMode      IngestMode
	IPAddress       string // "" → NULL
	UserAgent       string
	TraceID         string
	Metadata        json.RawMessage // always a compact JSON object
}

// DirectWriteCommand is one AL-5/AL-6 entry as the caller sent it (LLD
// §5.4). There is deliberately no tier field: the tier is derived from
// entry_type server-side and any caller-supplied value is ignored
// (AL-INV-6, AL-INV-11).
type DirectWriteCommand struct {
	IdempotencyKey  string
	TenantID        string
	EntryType       string
	Action          string
	Actor           ActorRef
	Target          *TargetRef
	OccurredAt      time.Time
	SourceService   string
	SourceEventType string
	IPAddress       string
	UserAgent       string
	TraceID         string
	Metadata        json.RawMessage
}

// MaxEntryTypeLen bounds entry_type (every taxonomy value is far shorter).
const MaxEntryTypeLen = 128

// MaxIdempotencyKeyLen bounds the key (it becomes source_event_id).
const MaxIdempotencyKeyLen = 256

// BuildDirectWriteEntry validates cmd and returns the audit row it
// produces, minus the store-assigned id/recorded_at. Errors are §17 domain
// errors: invalid_request (400), unknown_entry_type / invalid_actor /
// metadata_too_large (422).
func BuildDirectWriteEntry(cmd DirectWriteCommand, maxMetadataBytes int) (AuditEntry, error) {
	var zero AuditEntry
	if cmd.IdempotencyKey == "" || len(cmd.IdempotencyKey) > MaxIdempotencyKeyLen {
		return zero, NewError(ErrInvalidRequest, "idempotency key is required (1..256 chars)")
	}
	if !IsUUID(cmd.TenantID) {
		return zero, NewError(ErrInvalidRequest, "tenant_id is required and must be a UUID")
	}
	// Validate required string fields in a fixed order so the error returned
	// for a given invalid request is always the same field, regardless of
	// Go's randomized map iteration (which would make the first error
	// non-deterministic when multiple fields are missing).
	for _, fv := range [...]struct{ field, value string }{
		{"entry_type", cmd.EntryType},
		{"action", cmd.Action},
		{"source_service", cmd.SourceService},
		{"source_event_type", cmd.SourceEventType},
	} {
		if strings.TrimSpace(fv.value) == "" {
			return zero, NewError(ErrInvalidRequest, fv.field+" is required")
		}
	}
	for _, fv := range [...]struct {
		field, value string
		max          int
	}{
		{"entry_type", cmd.EntryType, MaxEntryTypeLen},
		{"action", cmd.Action, MaxActionLen},
		{"source_service", cmd.SourceService, MaxSourceServiceLen},
		{"source_event_type", cmd.SourceEventType, MaxSourceEventTypeLen},
		{"actor.display", cmd.Actor.Display, MaxActorDisplayLen},
		{"user_agent", cmd.UserAgent, MaxUserAgentLen},
		{"trace_id", cmd.TraceID, MaxTraceIDLen},
		{"ip_address", cmd.IPAddress, 64},
		{"actor.type", string(cmd.Actor.Type), 64},
		{"actor.id", cmd.Actor.ID, 64},
	} {
		if err := checkText(fv.field, fv.value, fv.max); err != nil {
			return zero, err
		}
	}
	if cmd.Target != nil {
		if err := checkText("target.type", cmd.Target.Type, MaxTargetTypeLen); err != nil {
			return zero, err
		}
		if err := checkText("target.id", cmd.Target.ID, MaxTargetIDLen); err != nil {
			return zero, err
		}
	}
	if cmd.OccurredAt.IsZero() {
		return zero, NewError(ErrInvalidRequest, "occurred_at is required (RFC 3339)")
	}
	if cmd.OccurredAt.After(time.Now().Add(MaxClockSkew)) {
		return zero, NewError(ErrInvalidRequest, "occurred_at is in the future")
	}
	if !IsDirectWriteEntryType(cmd.EntryType) {
		return zero, NewError(ErrUnknownEntryType, "entry_type "+cmd.EntryType+" is not a direct-write taxonomy value (LLD §7.1)")
	}
	if !DirectWriteProducerAllowed(cmd.EntryType, cmd.SourceService) {
		return zero, NewError(ErrUnknownEntryType, "entry_type "+cmd.EntryType+" is not accepted from source_service "+cmd.SourceService+" (LLD §7.1 producer restriction)")
	}
	tier, _ := TierFor(cmd.EntryType)
	if err := cmd.Actor.Validate(); err != nil {
		return zero, err
	}
	if cmd.Target != nil && strings.TrimSpace(cmd.Target.Type) == "" {
		return zero, NewError(ErrInvalidRequest, "target.type is required when target is present")
	}
	if cmd.IPAddress != "" && net.ParseIP(cmd.IPAddress) == nil {
		return zero, NewError(ErrInvalidRequest, "ip_address must be an IPv4 or IPv6 address")
	}
	meta, err := NormalizeMetadata(cmd.Metadata, maxMetadataBytes)
	if err != nil {
		return zero, err
	}
	return AuditEntry{
		OccurredAt:      cmd.OccurredAt.UTC(),
		TenantID:        strings.ToLower(cmd.TenantID),
		EntryType:       cmd.EntryType,
		Action:          cmd.Action,
		Actor:           ActorRef{Type: cmd.Actor.Type, ID: strings.ToLower(cmd.Actor.ID), Display: cmd.Actor.Display},
		Target:          normalizeTarget(cmd.Target),
		SourceService:   cmd.SourceService,
		SourceEventType: cmd.SourceEventType,
		SourceEventID:   cmd.IdempotencyKey,
		RetentionTier:   tier,
		IngestMode:      IngestDirectWrite,
		IPAddress:       cmd.IPAddress,
		UserAgent:       cmd.UserAgent,
		TraceID:         cmd.TraceID,
		Metadata:        meta,
	}, nil
}

// SameDirectWrite reports whether a replayed direct-write describes the entry
// already stored under its idempotency key. occurred_at, metadata and actor
// are not compared: a producer may restamp them, and redaction rewrites them.
func SameDirectWrite(stored, replay AuditEntry) bool {
	if stored.SourceService != replay.SourceService || stored.EntryType != replay.EntryType {
		return false
	}
	if (stored.Target == nil) != (replay.Target == nil) {
		return false
	}
	return stored.Target == nil ||
		(stored.Target.Type == replay.Target.Type && strings.EqualFold(stored.Target.ID, replay.Target.ID))
}

// MaxClockSkew is how far ahead of the server clock occurred_at may be. A row
// further ahead lands in audit_events_default and blocks that month's
// partition.
const MaxClockSkew = 24 * time.Hour

// reservedMetadataKeys are written only by the service's redaction path; a
// producer-supplied "_redacted" would exempt its row from erasure.
var reservedMetadataKeys = []string{"_redacted", "_redaction_task_id", "_redacted_at", "_redacted_on_ingest"}

func stripReservedKeys(m map[string]any) (removed bool) {
	for _, k := range reservedMetadataKeys {
		if _, ok := m[k]; ok {
			delete(m, k)
			removed = true
		}
	}
	return removed
}

// decodeNumbers decodes JSON keeping every number exact (json.Number).
func decodeNumbers(raw []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	return d.Decode(v)
}

// maxExponent bounds a metadata number's exponent: jsonb expands 1e700 into
// 701 digits when read back, past the size cap, and refuses far larger ones.
const maxExponent = 100

// longExponent cheaply finds text that could be such a number.
var longExponent = regexp.MustCompile(`\d[eE][+-]?\d{3}`)

// quoteHugeNumbers replaces every number beyond maxExponent in a
// decodeNumbers result with its text, reporting whether it changed anything.
func quoteHugeNumbers(v any) (any, bool) {
	changed := false
	switch x := v.(type) {
	case json.Number:
		if i := strings.IndexAny(string(x), "eE"); i >= 0 {
			if exp, err := strconv.Atoi(string(x)[i+1:]); err != nil || exp > maxExponent || exp < -maxExponent {
				return string(x), true
			}
		}
	case map[string]any:
		for k, e := range x {
			if out, c := quoteHugeNumbers(e); c {
				x[k], changed = out, true
			}
		}
	case []any:
		for i, e := range x {
			if out, c := quoteHugeNumbers(e); c {
				x[i], changed = out, true
			}
		}
	}
	return v, changed
}

// normalizeTarget returns a copy of t with a user target's UUID id lowercased.
func normalizeTarget(t *TargetRef) *TargetRef {
	if t == nil {
		return nil
	}
	return &TargetRef{Type: t.Type, ID: normalizeTargetID(t.Type, t.ID)}
}

// NormalizeMetadata returns raw as a compact JSON object ({} when absent),
// enforcing the object shape (chk_metadata_object) and the size cap
// (MAX_METADATA_BYTES, measured on the compact form).
func NormalizeMetadata(raw json.RawMessage, maxBytes int) (json.RawMessage, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return json.RawMessage(`{}`), nil
	}
	if trimmed[0] != '{' {
		return nil, NewError(ErrInvalidRequest, "metadata must be a JSON object")
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, trimmed); err != nil {
		return nil, NewError(ErrInvalidRequest, "metadata is not valid JSON")
	}
	if bytes.Contains(buf.Bytes(), []byte(`\u0000`)) {
		var v any
		if err := json.Unmarshal(buf.Bytes(), &v); err != nil {
			return nil, NewError(ErrInvalidRequest, "metadata is not valid JSON")
		}
		if jsonHasNUL(v) {
			return nil, NewError(ErrInvalidRequest, "metadata must not contain NUL bytes")
		}
	}
	if !utf8.Valid(buf.Bytes()) {
		return nil, NewError(ErrInvalidRequest, "metadata is not valid UTF-8")
	}
	// Decode only for a number that may be too large, or to rewrite: an escape
	// can hide a lone surrogate (which jsonb refuses) or a reserved key.
	rewrite := bytes.Contains(buf.Bytes(), []byte(`\u`)) || bytes.Contains(buf.Bytes(), []byte(`"_redact`))
	if rewrite || longExponent.Match(buf.Bytes()) {
		var m map[string]any
		if err := decodeNumbers(buf.Bytes(), &m); err != nil {
			return nil, NewError(ErrInvalidRequest, "metadata is not valid JSON")
		}
		if _, huge := quoteHugeNumbers(m); huge {
			return nil, NewError(ErrInvalidRequest, "metadata numbers must have an exponent within ±100")
		}
		if rewrite {
			stripReservedKeys(m)
			// No HTML escaping: it would grow <, > and & six-fold against the cap.
			var out bytes.Buffer
			enc := json.NewEncoder(&out)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(m); err != nil {
				return nil, NewError(ErrInvalidRequest, "metadata is not valid JSON")
			}
			buf = *bytes.NewBuffer(bytes.TrimSuffix(out.Bytes(), []byte("\n")))
		}
	}
	if maxBytes > 0 && buf.Len() > maxBytes {
		return nil, NewError(ErrMetadataTooLarge, "metadata exceeds the size cap").
			WithDetails(map[string]any{"limit_bytes": maxBytes, "size_bytes": buf.Len()})
	}
	return json.RawMessage(buf.Bytes()), nil
}
