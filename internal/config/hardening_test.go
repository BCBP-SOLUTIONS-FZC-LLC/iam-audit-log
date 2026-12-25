package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoadServer_DocsTokenRequiredInProd(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://app")
	t.Setenv("MIGRATION_DATABASE_URL", "postgres://mig")
	t.Setenv("AUDIT_ARCHIVE_OBJECT_LOCK_MODE", "COMPLIANCE")
	t.Setenv("APP_ENV", "prod")
	t.Setenv("PGSSLMODE", "verify-full")
	for _, q := range InboundQueues() {
		t.Setenv(q.EnvVar, "http://sqs/000/"+q.Name)
	}
	t.Setenv("DOCS_ENABLED", "true")
	t.Setenv("DOCS_AUTH_TOKEN", "")
	_, err := LoadServer("v")
	if err == nil || !strings.Contains(err.Error(), "DOCS_AUTH_TOKEN") {
		t.Fatalf("err = %v", err)
	}
	t.Setenv("DOCS_AUTH_TOKEN", "s3cret")
	c, err := LoadServer("v")
	if err != nil || !c.DocsEnabled || c.DocsAuthToken != "s3cret" {
		t.Fatalf("c=%+v err=%v", c.DocsEnabled, err)
	}
	if c.ShutdownDrain != 5*time.Second {
		t.Errorf("prod drain default = %v", c.ShutdownDrain)
	}
	t.Setenv("DOCS_ENABLED", "false")
	t.Setenv("DOCS_AUTH_TOKEN", "")
	if _, err := LoadServer("v"); err != nil {
		t.Errorf("docs disabled needs no token: %v", err)
	}
}

func TestLoadServer_ShutdownDrain(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://app")
	c, err := LoadServer("v")
	if err != nil || c.ShutdownDrain != 0 {
		t.Fatalf("dev default drain = %v err=%v", c.ShutdownDrain, err)
	}
	t.Setenv("SHUTDOWN_DRAIN", "2s")
	if c, _ = LoadServer("v"); c.ShutdownDrain != 2*time.Second {
		t.Errorf("drain = %v", c.ShutdownDrain)
	}
	t.Setenv("SHUTDOWN_DRAIN", "45s")
	if _, err := LoadServer("v"); err == nil || !strings.Contains(err.Error(), "SHUTDOWN_DRAIN") {
		t.Errorf("err = %v", err)
	}
}

func TestLoadServer_DLQURLDerivationValidated(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://app")
	t.Setenv("AUTH_AUDIT_QUEUE_URL", "http://sqs/000/prod-auth-audit-q")
	c, err := LoadServer("v")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Queues[0].DLQURL; got != "http://sqs/000/prod-auth-audit-q-dlq" {
		t.Errorf("derived = %q", got)
	}
	if c.Queues[1].DLQURL != "" {
		t.Error("an unset queue has no DLQ")
	}

	t.Setenv("AUTH_AUDIT_QUEUE_URL", "http://sqs/000/something-else")
	if _, err := LoadServer("v"); err == nil || !strings.Contains(err.Error(), "AUTH_AUDIT_DLQ_URL") {
		t.Fatalf("underivable DLQ must fail: %v", err)
	}
	t.Setenv("AUTH_AUDIT_DLQ_URL", "http://sqs/000/custom-dlq")
	c, err = LoadServer("v")
	if err != nil || c.Queues[0].DLQURL != "http://sqs/000/custom-dlq" {
		t.Fatalf("override: %v %q", err, c.Queues[0].DLQURL)
	}
	t.Setenv("AUTH_AUDIT_DLQ_URL", "not a url")
	if _, err := LoadServer("v"); err == nil {
		t.Error("invalid override must fail")
	}
}

func TestVerifiedTLS(t *testing.T) {
	t.Setenv("PGSSLMODE", "")
	for dsn, ok := range map[string]bool{
		"":                                    true, // reported as missing elsewhere
		"postgres://h/db?sslmode=verify-full": true,
		"host=h sslmode=verify-ca dbname=d":   true,
		"postgres://h/db?sslmode=require":     false,
		"postgres://h/db?sslmode=disable":     false,
		"host=h dbname=d":                     false,
		"postgresql://h/db":                   false,
	} {
		if got := len(verifiedTLS("X", dsn)) == 0; got != ok {
			t.Errorf("%q: accepted = %v, want %v", dsn, got, ok)
		}
	}
}

func TestLoadServer_CallerBindingsAndDevOnlySettings(t *testing.T) {
	clearEnv(t)
	t.Setenv("DATABASE_URL", "postgres://app")
	t.Setenv("INTERNAL_CALLER_BINDINGS", `{"p":{"roles":["iam-system"],"sources":["s"]}}`)
	c, err := LoadServer("v")
	if err != nil || len(c.CallerBindings) != 1 {
		t.Fatalf("bindings = %v err = %v", c.CallerBindings, err)
	}
	for _, bad := range []string{`{`, `{}`, `{"p":{"roles":[],"sources":[]}}`} {
		t.Setenv("INTERNAL_CALLER_BINDINGS", bad)
		if _, err := LoadServer("v"); err == nil || !strings.Contains(err.Error(), "INTERNAL_CALLER_BINDINGS") {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
	t.Setenv("INTERNAL_CALLER_BINDINGS", "")
	t.Setenv("APP_ENV", "staging")
	t.Setenv("AWS_ENDPOINT_URL", "http://floci")
	t.Setenv("AUDIT_HOT_WINDOW_DAYS", "4000")
	_, err = LoadServer("v")
	for _, want := range []string{"AWS_ENDPOINT_URL", "AUDIT_HOT_WINDOW_DAYS"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s: %v", want, err)
		}
	}
}

func TestLoadReconciler_ProdRequiresVerifiedTLS(t *testing.T) {
	clearEnv(t)
	t.Setenv("PGSSLMODE", "")
	t.Setenv("APP_ENV", "prod")
	t.Setenv("RECONCILER_DATABASE_URL", "postgres://r/db?sslmode=require")
	if _, err := LoadReconciler("v", "reconcile"); err == nil || !strings.Contains(err.Error(), "verify-full") {
		t.Errorf("err = %v", err)
	}
	t.Setenv("RECONCILER_DATABASE_URL", "postgres://r/db?sslmode=verify-full")
	if _, err := LoadReconciler("v", "reconcile"); err != nil {
		t.Errorf("verify-full: %v", err)
	}
}
