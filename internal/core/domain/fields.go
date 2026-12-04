package domain

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// Field caps for free-text audit columns (direct-write rejects, the bus
// builder sanitizes: an event already on the bus must never be dropped).
const (
	MaxTargetIDLen        = 256
	MaxTargetTypeLen      = 64
	MaxActionLen          = 128
	MaxSourceEventTypeLen = 128
	MaxSourceServiceLen   = 128
	MaxActorDisplayLen    = 256
	MaxUserAgentLen       = 512
	MaxTraceIDLen         = 128
	// MaxFilterValueLen bounds the free-text query filters (target_type,
	// target_id, source_service).
	MaxFilterValueLen = 256
)

// MarkerSanitized is set in bus metadata when a text field had NUL bytes
// stripped or was truncated to its cap.
const MarkerSanitized = "_sanitized"

// HasNUL reports whether s contains a NUL byte, which Postgres text and jsonb
// cannot store.
func HasNUL(s string) bool { return strings.IndexByte(s, 0) >= 0 }

// checkText rejects a NUL byte or a value over max bytes (400 invalid_request).
func checkText(field, v string, limit int) error {
	if HasNUL(v) {
		return NewError(ErrInvalidRequest, field+" must not contain NUL bytes")
	}
	if len(v) > limit {
		return NewError(ErrInvalidRequest, field+" must be at most "+itoa(limit)+" bytes")
	}
	return nil
}

func itoa(n int) string { return strconv.Itoa(n) }

// jsonHasNUL reports whether any string or key in the decoded JSON value
// contains a NUL byte (jsonb rejects \u0000).
func jsonHasNUL(v any) bool {
	switch x := v.(type) {
	case string:
		return HasNUL(x)
	case []any:
		for _, e := range x {
			if jsonHasNUL(e) {
				return true
			}
		}
	case map[string]any:
		for k, e := range x {
			if HasNUL(k) || jsonHasNUL(e) {
				return true
			}
		}
	}
	return false
}

// stripNULJSON returns v with NUL bytes removed from every string and key,
// and whether anything changed.
func stripNULJSON(v any) (any, bool) {
	switch x := v.(type) {
	case string:
		if HasNUL(x) {
			return strings.ReplaceAll(x, "\x00", ""), true
		}
	case []any:
		changed := false
		for i, e := range x {
			if n, c := stripNULJSON(e); c {
				x[i], changed = n, true
			}
		}
		return x, changed
	case map[string]any:
		changed := false
		for k, e := range x {
			n, c := stripNULJSON(e)
			if HasNUL(k) {
				delete(x, k)
				x[strings.ReplaceAll(k, "\x00", "")] = n
				changed = true
				continue
			}
			if c {
				x[k], changed = n, true
			}
		}
		return x, changed
	}
	return v, false
}

// sanitizeText strips NUL bytes and truncates to max bytes on a rune
// boundary; changed reports whether the value was altered.
func sanitizeText(s string, limit int) (out string, changed bool) {
	if HasNUL(s) {
		s, changed = strings.ReplaceAll(s, "\x00", ""), true
	}
	if len(s) > limit {
		s = s[:limit]
		for s != "" && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		changed = true
	}
	return s, changed
}

// normalizeTargetID lowercases a UUID-shaped id for user targets so the
// redaction match (target_id = subject::text) is case-insensitive in effect.
func normalizeTargetID(typ, id string) string {
	if (typ == "user" || typ == "subject") && IsUUID(id) {
		return strings.ToLower(id)
	}
	return id
}
