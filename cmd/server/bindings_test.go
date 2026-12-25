package main

import (
	"testing"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/config"
)

func TestCallerBindings(t *testing.T) {
	got := callerBindings(map[string]config.CallerBinding{"p": {Roles: []string{"r"}, Sources: []string{"s"}}})
	if b := got["p"]; len(got) != 1 || b.Roles[0] != "r" || b.Sources[0] != "s" {
		t.Errorf("bindings = %+v", got)
	}
}
