package unit_test

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"time"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/cmd/reconciler/jobs"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type helmValues struct {
	ReplicaCount  int               `yaml:"replicaCount"`
	Env           map[string]string `yaml:"env"`
	ServerEnv     map[string]string `yaml:"serverEnv"`
	ReconcilerEnv map[string]string `yaml:"reconcilerEnv"`
	Secrets       map[string]struct {
		Keys []string `yaml:"keys"`
	} `yaml:"secrets"`
	Ingress struct {
		Hosts []struct {
			Paths []struct {
				Path string `yaml:"path"`
			} `yaml:"paths"`
		} `yaml:"hosts"`
	} `yaml:"ingress"`
	Cronjobs map[string]struct {
		JobName           string `yaml:"jobName"`
		ConcurrencyPolicy string `yaml:"concurrencyPolicy"`
		ActiveDeadline    int    `yaml:"activeDeadlineSeconds"`
	} `yaml:"cronjobs"`
	NetworkPolicy struct {
		Enabled                bool             `yaml:"enabled"`
		InternalCallers        []map[string]any `yaml:"internalCallers"`
		AllowNoInternalCallers bool             `yaml:"allowNoInternalCallers"`
		Egress                 struct {
			AllowUnrestricted bool `yaml:"allowUnrestricted"`
		} `yaml:"egress"`
	} `yaml:"networkPolicy"`
	Mesh struct {
		AcknowledgeNoMesh   bool `yaml:"acknowledgeNoMesh"`
		AuthorizationPolicy struct {
			Enabled                    bool     `yaml:"enabled"`
			InternalCallerPrincipals   []string `yaml:"internalCallerPrincipals"`
			ProvenanceReaderPrincipals []string `yaml:"provenanceReaderPrincipals"`
		} `yaml:"authorizationPolicy"`
	} `yaml:"mesh"`
}

func loadValues(t *testing.T) helmValues {
	t.Helper()
	var v helmValues
	repoYAML(t, "deploy/helm/values.yaml", &v)
	return v
}

// Implementation rule 5 / LLD §3.3.2: each composition root's Secret holds
// only its own role's DSN — the server can never read the audit_reconciler
// DSN and the reconciler can never read the audit_app one.
func TestHelm_PerRootSecretsNeverShareRoleDSNs(t *testing.T) {
	v := loadValues(t)
	server, recon := v.Secrets["server"].Keys, v.Secrets["reconciler"].Keys
	if !slices.Contains(server, "DATABASE_URL") || slices.Contains(server, "RECONCILER_DATABASE_URL") {
		t.Errorf("server secret keys = %v", server)
	}
	if !slices.Contains(recon, "RECONCILER_DATABASE_URL") || slices.Contains(recon, "DATABASE_URL") || slices.Contains(recon, "MIGRATION_DATABASE_URL") {
		t.Errorf("reconciler secret keys = %v", recon)
	}
	if v.ServerEnv["DB_APP_ROLE"] != "audit_app" || v.ReconcilerEnv["DB_RECONCILER_ROLE"] != "audit_reconciler" {
		t.Error("role names must match LLD §4.3")
	}
	if _, leak := v.ServerEnv["DB_RECONCILER_ROLE"]; leak {
		t.Error("server env must not carry the reconciler role")
	}
}

// HLD §5.7 / LLD §13: 3 replicas; production-safe defaults.
func TestHelm_ProductionDefaults(t *testing.T) {
	v := loadValues(t)
	if v.ReplicaCount != 3 {
		t.Errorf("replicaCount = %d, want 3", v.ReplicaCount)
	}
	if v.Env["AUDIT_ARCHIVE_OBJECT_LOCK_MODE"] != "COMPLIANCE" || v.Env["APP_ENV"] != "prod" {
		t.Errorf("env defaults = %v", v.Env)
	}
	// Observability identity (Enterprise Platform Observability Standard):
	// the platform libraries reject an environment outside the vocabulary
	// and refuse to start without a domain.
	if v.Env["OBSERVABILITY_DOMAIN"] != "iam" {
		t.Errorf("OBSERVABILITY_DOMAIN = %q, want iam", v.Env["OBSERVABILITY_DOMAIN"])
	}
	if v.ServerEnv["PG_MAX_CONNS"] != "20" {
		t.Error("audit pool is 20 conns via PgBouncer (HLD §7.1)")
	}
	for _, j := range v.Cronjobs {
		if j.ConcurrencyPolicy != "Forbid" {
			t.Errorf("CronJob %s must be singleton per run (LLD §13)", j.JobName)
		}
	}
}

// LLD §8.7 / RB-7: the redaction-retry job has a singleton CronJob that
// dispatches the registered job name.
func TestHelm_RedactionRetryCronJob(t *testing.T) {
	j, ok := loadValues(t).Cronjobs["redactionRetry"]
	if !ok {
		t.Fatal("cronjobs.redactionRetry missing")
	}
	if j.JobName != "redaction-retry" || j.ConcurrencyPolicy != "Forbid" {
		t.Errorf("redactionRetry = %+v", j)
	}
}

// D-18: the daily redaction-sweep CronJob (defense in depth behind the
// ingest-time check).
func TestHelm_RedactionSweepCronJob(t *testing.T) {
	v := loadValues(t)
	j, ok := v.Cronjobs["redactionSweep"]
	if !ok {
		t.Fatal("cronjobs.redactionSweep missing")
	}
	if j.JobName != "redaction-sweep" || j.ConcurrencyPolicy != "Forbid" {
		t.Errorf("redactionSweep = %+v", j)
	}
	if v.ReconcilerEnv["REDACTION_SWEEP_WINDOW"] == "" {
		t.Error("reconcilerEnv.REDACTION_SWEEP_WINDOW missing")
	}
}

// LLD §5.2 / §10.2: only /api/v1/audit is gateway-routed; /internal never.
func TestHelm_IngressExposesOnlyPublicAuditAPI(t *testing.T) {
	for _, h := range loadValues(t).Ingress.Hosts {
		for _, p := range h.Paths {
			if p.Path != "/api/v1/audit" {
				t.Errorf("ingress path %q — only /api/v1/audit may be gateway-routed", p.Path)
			}
		}
	}
}

// LLD §10.2: /api/v1/internal/* is identity-checked, not header-trusted.
// The defaults ship the Istio AuthorizationPolicy with named caller
// principals and a NetworkPolicy caller allow-list (never the whole
// namespace), and the templates refuse to render production without them.
func TestHelm_InternalRoutesRequireMeshIdentity(t *testing.T) {
	v := loadValues(t)
	if !v.Mesh.AuthorizationPolicy.Enabled || len(v.Mesh.AuthorizationPolicy.InternalCallerPrincipals) == 0 || v.Mesh.AcknowledgeNoMesh {
		t.Errorf("mesh defaults = %+v: the AuthorizationPolicy with caller principals must be on", v.Mesh)
	}
	for _, p := range v.Mesh.AuthorizationPolicy.InternalCallerPrincipals {
		if !strings.HasPrefix(p, "cluster.local/ns/") || strings.Contains(p, "*") {
			t.Errorf("principal %q must be an exact SPIFFE id", p)
		}
	}
	// D-31 / LLD AL-7: the cross-tenant provenance read has its own list (a
	// reader need not be a writer) and is never given to a Commercial service.
	readers := v.Mesh.AuthorizationPolicy.ProvenanceReaderPrincipals
	if len(readers) == 0 {
		t.Error("mesh.authorizationPolicy.provenanceReaderPrincipals must not be empty")
	}
	for _, p := range readers {
		if !strings.HasPrefix(p, "cluster.local/ns/") || strings.Contains(p, "*") {
			t.Errorf("principal %q must be an exact SPIFFE id", p)
		}
		if strings.HasPrefix(p, "cluster.local/ns/commercial/") || strings.HasPrefix(p, "cluster.local/ns/billing/") {
			t.Errorf("AL-7 reader %q: Commercial services have no cross-tenant read (D-31)", p)
		}
	}
	// C-IAM-12 (rev 0.48): Notification writes config.tenant_setting.changed
	// (AL-5) and has no AL-7 read, so it is a writer only, in both lists.
	const notifPrincipal = "cluster.local/ns/notification/sa/notification-api"
	if !slices.Contains(v.Mesh.AuthorizationPolicy.InternalCallerPrincipals, notifPrincipal) {
		t.Errorf("internalCallerPrincipals must list %s (C-IAM-12)", notifPrincipal)
	}
	if slices.Contains(readers, notifPrincipal) {
		t.Errorf("%s must not be an AL-7 reader", notifPrincipal)
	}
	foundNotif := false
	for _, c := range v.NetworkPolicy.InternalCallers {
		ns, _ := c["namespaceSelector"].(map[string]any)
		ps, _ := c["podSelector"].(map[string]any)
		if fmt.Sprint(ns["matchLabels"]) == "map[kubernetes.io/metadata.name:notification]" &&
			fmt.Sprint(ps["matchLabels"]) == "map[app.kubernetes.io/name:notification-api]" {
			foundNotif = true
		}
	}
	if !foundNotif {
		t.Error("networkPolicy.internalCallers must admit notification/notification-api (C-IAM-12)")
	}
	if !v.NetworkPolicy.Enabled || len(v.NetworkPolicy.InternalCallers) == 0 || v.NetworkPolicy.AllowNoInternalCallers {
		t.Errorf("networkPolicy defaults = %+v: an explicit internal caller list is required", v.NetworkPolicy)
	}
	np := string(repoFile(t, "deploy/helm/templates/networkpolicy.yaml"))
	if regexp.MustCompile(`(?m)^\s*- podSelector: \{\}`).MatchString(np) {
		t.Error("networkpolicy.yaml admits every pod in the namespace (podSelector: {})")
	}
	mesh := string(repoFile(t, "deploy/helm/templates/mesh.yaml"))
	for _, want := range []string{
		`paths: ["/api/v1/internal/audit-entries", "/api/v1/internal/audit-entries:batch"]`,
		`paths: ["/api/v1/internal/audit/events", "/api/v1/internal/audit/events/*"]`,
		`paths: ["/api/v1/audit/*"]`, `notPrincipals: ["*"]`,
		"APP_ENV=prod requires mesh.authorizationPolicy.enabled", "requires mesh.authorizationPolicy.internalCallerPrincipals",
		"requires mesh.authorizationPolicy.provenanceReaderPrincipals",
	} {
		if !strings.Contains(mesh, want) {
			t.Errorf("mesh.yaml missing %q", want)
		}
	}
	// Egress: the 443 / 5432+6432 / 4317 rules take values-driven destinations,
	// and prod refuses to render without them (or an explicit exception).
	for _, want := range []string{
		`include "iam-audit-log.egressTo" $eg.aws`, `include "iam-audit-log.egressTo" $eg.postgres`,
		`include "iam-audit-log.egressTo" $eg.otel`, "APP_ENV=prod requires networkPolicy.egress.%s.cidrs",
		"allowUnrestricted",
	} {
		if !strings.Contains(np, want) {
			t.Errorf("networkpolicy.yaml missing %q", want)
		}
	}
	if v.NetworkPolicy.Egress.AllowUnrestricted {
		t.Error("networkPolicy.egress.allowUnrestricted must default to false")
	}
	if !strings.Contains(np, "networkPolicy.internalCallers must list") {
		t.Error("networkpolicy.yaml must refuse an empty internal caller list")
	}
	if !strings.Contains(string(repoFile(t, "deploy/helm/templates/cronjobs.yaml")), `sidecar.istio.io/inject: "false"`) {
		t.Error("CronJob pods must opt out of sidecar injection (a sidecar keeps the Job from completing)")
	}
}

// D-35 (rev 0.54): the token issuer's serving and relay accounts are writers
// (AL-5/AL-6) admitted by mTLS identity and pod label, and never AL-7 readers,
// in the mesh policy or through any other rule of it.
func TestHelm_TokenIssuerIsWriterOnly(t *testing.T) {
	v := loadValues(t)
	mp := v.Mesh.AuthorizationPolicy
	for _, sa := range []string{"platform-token-issuer", "platform-token-issuer-relay"} {
		p := "cluster.local/ns/platform-token-issuer/sa/" + sa
		if !slices.Contains(mp.InternalCallerPrincipals, p) {
			t.Errorf("internalCallerPrincipals must list %s", p)
		}
		if slices.Contains(mp.ProvenanceReaderPrincipals, p) {
			t.Errorf("%s must not be an AL-7 reader", p)
		}
		found := false
		for _, c := range v.NetworkPolicy.InternalCallers {
			ns, _ := c["namespaceSelector"].(map[string]any)
			ps, _ := c["podSelector"].(map[string]any)
			if fmt.Sprint(ns["matchLabels"]) == "map[kubernetes.io/metadata.name:platform-token-issuer]" &&
				fmt.Sprint(ps["matchLabels"]) == "map[app.kubernetes.io/name:"+sa+"]" {
				found = true
			}
		}
		if !found {
			t.Errorf("networkPolicy.internalCallers must admit platform-token-issuer/%s", sa)
		}
	}
}

// The tender-worker restore job reads provenance (AL-7) and writes nothing: it
// must not be able to POST audit entries, and the NetworkPolicy still admits it.
func TestHelm_TenderWorkerIsReaderOnly(t *testing.T) {
	v := loadValues(t)
	const p = "cluster.local/ns/tender-app/sa/tender-worker"
	if slices.Contains(v.Mesh.AuthorizationPolicy.InternalCallerPrincipals, p) {
		t.Errorf("%s must not be an AL-5/AL-6 writer", p)
	}
	if !slices.Contains(v.Mesh.AuthorizationPolicy.ProvenanceReaderPrincipals, p) {
		t.Errorf("%s must be an AL-7 reader", p)
	}
	if !strings.Contains(fmt.Sprint(v.NetworkPolicy.InternalCallers), "app.kubernetes.io/name:tender-worker") {
		t.Error("networkPolicy.internalCallers must still admit tender-worker")
	}
}

// Server-only selectors, prod gateway identification, digest pinning, the CA
// mount hooks and bounded scratch space.
func TestHelm_ChartHardening(t *testing.T) {
	read := func(f string) string { return string(repoFile(t, "deploy/helm/"+f)) }
	for f, wants := range map[string][]string{
		"Chart.yaml":                {`kubeVersion: ">=1.30.0-0"`},
		"templates/_helpers.tpl":    {"app.kubernetes.io/component: server", "@{{ .Values.image.digest }}"},
		"templates/deployment.yaml": {"serverSelectorLabels", "iam-audit-log.image", ".Values.extraVolumes", "sizeLimit:"},
		"templates/cronjobs.yaml":   {"iam-audit-log.image", "$.Values.extraVolumes", "sizeLimit:"},
		"templates/pdb.yaml":        {"serverSelectorLabels"},
		"templates/service.yaml":    {"serverSelectorLabels"},
		"templates/mesh.yaml":       {"APP_ENV=prod requires the gateway to be identified"},
	} {
		s := read(f)
		for _, w := range wants {
			if !strings.Contains(s, w) {
				t.Errorf("%s missing %q", f, w)
			}
		}
	}
	v := loadValues(t)
	if v.ServerEnv["SQS_RETRY_BACKOFF"] != "60s" || v.ServerEnv["SQS_MAX_RETRY_BACKOFF"] != "15m" {
		t.Error("serverEnv must set the SQS retry backoff")
	}
}

// The release scans before it pushes, deploys by digest with an environment
// values file, and the health gate fails closed.
func TestReleaseWorkflow_Contract(t *testing.T) {
	wf := string(repoFile(t, ".github/workflows/release.yml"))
	scan, push := strings.Index(wf, "name: Scan image for CVEs"), strings.Index(wf, "name: Build and push")
	if scan < 0 || push < 0 || scan > push {
		t.Error("the image must be scanned before it is pushed")
	}
	for _, w := range []string{
		"vars.DEPLOY_VALUES_FILE", "helm template", `--set image.digest="$IMAGE_DIGEST"`,
		"set -euo pipefail", "// empty", "or vector(0)",
	} {
		if !strings.Contains(wf, w) {
			t.Errorf("release.yml missing %q", w)
		}
	}
}

// s3-lifecycle.tf never expires an archive object before its tier's Object
// Lock retention (domain.RetainUntil), and cleans up versioned exports.
func TestTerraform_ArchiveLifecycle(t *testing.T) {
	tf := string(repoFile(t, "deploy/terraform/s3-lifecycle.tf"))
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tier := range domain.RetainedTiers {
		m := regexp.MustCompile(`"` + string(tier) + `"\s*=\s*(\d+)`).FindStringSubmatch(tf)
		if m == nil {
			t.Errorf("no expiry for %s", tier)
			continue
		}
		days, _ := strconv.Atoi(m[1])
		longest := 0
		for y := 0; y < 4; y++ { // every leap-year alignment
			from := now.AddDate(y, 0, 0)
			longest = max(longest, int(domain.RetainUntil(tier, from).Sub(from).Hours()/24))
		}
		if days < longest {
			t.Errorf("%s expires after %d days, before the %d-day retention", tier, days, longest)
		}
	}
	for _, w := range []string{"noncurrent_version_expiration", "expired_object_delete_marker", "abort_incomplete_multipart_upload", "REPLACES"} {
		if !strings.Contains(tf, w) {
			t.Errorf("s3-lifecycle.tf missing %q", w)
		}
	}
}

// LLD §13 rev 0.19: pod labels published for callers' NetworkPolicy selectors.
func TestHelm_PodLabels(t *testing.T) {
	helpers := string(repoFile(t, "deploy/helm/templates/_helpers.tpl"))
	for _, l := range []string{"app.kubernetes.io/name:", "app.kubernetes.io/instance:"} {
		if !strings.Contains(helpers, l) {
			t.Errorf("selector labels missing %s", l)
		}
	}
}

// AL-INV-10: the IRSA role cannot publish; the archive cannot be deleted or
// its lock bypassed (LLD §10.4, §13); Glue is read-only (§7.3.1).
func TestIAMPolicy_LeastPrivilege(t *testing.T) {
	var policy struct {
		Statement []struct {
			Effect   string   `json:"Effect"`
			Action   []string `json:"Action"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal(repoFile(t, "deploy/iam/policy.json"), &policy); err != nil {
		t.Fatal(err)
	}
	var denied []string
	for _, s := range policy.Statement {
		for _, a := range s.Action {
			if s.Effect == "Allow" && a == "sqs:SendMessage" {
				// D-22: poison messages go to the source queue's own DLQ only.
				for _, r := range s.Resource {
					if !strings.HasSuffix(r, "-audit-q-dlq") || strings.Contains(r, "*") {
						t.Errorf("sqs:SendMessage allowed on %s — only the audit DLQs (D-22)", r)
					}
				}
				continue
			}
			if s.Effect == "Allow" && (strings.HasPrefix(a, "sns:") || a == "s3:DeleteObject" || strings.HasSuffix(a, ":*")) {
				t.Errorf("forbidden Allow %s", a)
			}
			if s.Effect == "Allow" && strings.HasPrefix(a, "glue:") && !strings.HasPrefix(a, "glue:Get") {
				t.Errorf("Glue must be read-only, got %s", a)
			}
			if s.Effect == "Deny" {
				denied = append(denied, a)
			}
		}
	}
	for _, a := range []string{"s3:DeleteObject", "s3:DeleteObjectVersion", "s3:BypassGovernanceRetention"} {
		if !slices.Contains(denied, a) {
			t.Errorf("policy must explicitly Deny %s", a)
		}
	}
}

// LLD §12: every env var in the configuration table is documented in
// .env-example (schedules live in the Helm CronJobs instead).
func TestEnvExample_CoversLLDConfigTable(t *testing.T) {
	example := string(repoFile(t, ".env-example"))
	for _, k := range []string{
		"DATABASE_URL", "DB_APP_ROLE", "DB_RECONCILER_ROLE", "SERVICE_NAME", "APP_PORT", "METRICS_PORT",
		"SQS_MAX_RECEIVE_COUNT", "SQS_VISIBILITY_TIMEOUT", "GLUE_REGISTRY_REGION",
		"AUDIT_ARCHIVE_BUCKET", "AUDIT_ARCHIVE_KMS_KEY", "AUDIT_ARCHIVE_OBJECT_LOCK_MODE",
		"AUDIT_HOT_WINDOW_DAYS", "AUDIT_PRECREATE_MONTHS", "AUDIT_WRITABLE_TRAILING_MONTHS",
		"AUDIT_DEFAULT_QUERY_WINDOW_DAYS", "CATALOG_BASE_URL", "CATALOG_PLANS_POLL_INTERVAL",
		"CATALOG_PLANS_POLL_TIMEOUT", "MAX_INGEST_BATCH", "MAX_METADATA_BYTES", "EXPORT_SIGNED_URL_TTL",
		"PROCESSED_EVENTS_TTL_DAYS", "INGEST_BATCH_RATE_LIMIT_RPS", "INGEST_BATCH_RATE_LIMIT_BURST",
	} {
		if !regexp.MustCompile(`(?m)^` + k + `=`).MatchString(example) {
			t.Errorf(".env-example missing %s", k)
		}
	}
	for _, sched := range []string{`schedule: "0 2 * * *"`, `schedule: "0 3 * * *"`} {
		if !strings.Contains(string(repoFile(t, "deploy/helm/values.yaml")), sched) {
			t.Errorf("Helm CronJobs missing LLD §12 default %s", sched)
		}
	}
}

// LLD §13: one image, both binaries, non-root, digest-pinned bases.
func TestDockerfile_Contract(t *testing.T) {
	df := string(repoFile(t, "Dockerfile"))
	for _, want := range []string{
		"-o /out/iam-audit-log-server ./cmd/server",
		"-o /out/iam-audit-log-reconciler ./cmd/reconciler",
		"USER nonroot:nonroot",
		`ENTRYPOINT ["/iam-audit-log-server"]`,
	} {
		if !strings.Contains(df, want) {
			t.Errorf("Dockerfile missing %q", want)
		}
	}
	for _, line := range strings.Split(df, "\n") {
		if strings.HasPrefix(line, "FROM ") && !strings.Contains(line, "@sha256:") {
			t.Errorf("unpinned base image: %s", line)
		}
	}
}

// Each CronJob's activeDeadlineSeconds must outlast its job's run deadline,
// and the job's lease TTL (deadline + margin) must expire before the Job's
// own deadline passes by more than the margin: a stalled run frees its lease
// promptly, and a frequent job is not locked out by a crashed run.
func TestHelm_CronJobDeadlinesMatchJobDeadlines(t *testing.T) {
	v := loadValues(t)
	timeout, err := time.ParseDuration(v.ReconcilerEnv["RECONCILER_TIMEOUT"])
	if err != nil {
		t.Fatalf("RECONCILER_TIMEOUT: %v", err)
	}
	for name, j := range v.Cronjobs {
		if _, ok := jobs.Registry()[j.JobName]; !ok {
			t.Errorf("cronjobs.%s: job %q is not registered", name, j.JobName)
			continue
		}
		deadline := jobs.JobDeadline(j.JobName, timeout)
		active := time.Duration(j.ActiveDeadline) * time.Second
		if active <= deadline {
			t.Errorf("cronjobs.%s: activeDeadlineSeconds %v must exceed the job deadline %v", name, active, deadline)
		}
		if lease := jobs.LeaseTTL(j.JobName, timeout); lease > active {
			t.Errorf("cronjobs.%s: lease TTL %v outlives activeDeadlineSeconds %v", name, lease, active)
		}
	}
	if jobs.LeaseTTL("redaction-retry", timeout) >= 15*time.Minute {
		t.Error("redaction-retry runs every 15m: its lease must expire before the next run")
	}
}

// Every mesh writer is bound to its role and source_service, and no binding
// names a principal that is not a writer.
func TestHelm_CallerBindingsMatchWriters(t *testing.T) {
	var v struct {
		Mesh struct {
			AuthorizationPolicy struct {
				InternalCallerPrincipals []string                        `yaml:"internalCallerPrincipals"`
				CallerBindings           map[string]domain.CallerBinding `yaml:"callerBindings"`
			} `yaml:"authorizationPolicy"`
		} `yaml:"mesh"`
	}
	repoYAML(t, "deploy/helm/values.yaml", &v)
	mp := v.Mesh.AuthorizationPolicy
	if len(mp.CallerBindings) != len(mp.InternalCallerPrincipals) {
		t.Errorf("%d bindings for %d writers", len(mp.CallerBindings), len(mp.InternalCallerPrincipals))
	}
	for _, p := range mp.InternalCallerPrincipals {
		b, ok := mp.CallerBindings[p]
		if !ok || len(b.Roles) != 1 || len(b.Sources) != 1 || !strings.HasSuffix(p, "/sa/"+strings.TrimSuffix(b.Sources[0], "-relay")) && !strings.HasSuffix(p, "-relay") {
			t.Errorf("%s: binding %+v", p, b)
		}
	}
}

// The prod render guards: a writer without a binding, or an unidentified
// gateway, refuses to render. Needs the helm binary; skipped without it.
func TestHelm_ProdRenderGuards(t *testing.T) {
	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("helm not installed")
	}
	render := func(extra ...string) (string, error) {
		args := append([]string{"template", "x", "../../deploy/helm", "-f", "../../deploy/helm/values-prod.example.yaml"}, extra...)
		out, err := exec.Command(helm, args...).CombinedOutput()
		return string(out), err
	}
	if out, err := render(); err != nil {
		t.Fatalf("the example prod values must render: %s", out)
	}
	for want, set := range map[string]string{
		"callerBindings entry": "mesh.authorizationPolicy.internalCallerPrincipals={cluster.local/ns/x/sa/unbound}",
		"gateway":              "networkPolicy.ingressControllerPodSelector=null",
	} {
		if out, err := render("--set", set); err == nil || !strings.Contains(out, want) {
			t.Errorf("%s: render must fail mentioning %q, got %v", set, want, err)
		}
	}
}
