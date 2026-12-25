package unit_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/adapter/outbound/metrics"
)

// registeredMetrics returns every collector name constructed in
// buildCollectors() (business.go is the sole registration file, §11): the
// names passed to gincommon.New* / NewShared*Vec, and the Name: literal of
// the one prometheus.NewGaugeFunc.
func registeredMetrics(t *testing.T) map[string]bool {
	t.Helper()
	src := string(repoFile(t, "internal/adapter/outbound/metrics/business.go"))
	out := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?:Name:\s*|gincommon\.New\w+\([^,]+,\s*)"([a-z0-9_]+)"`).FindAllStringSubmatch(src, -1) {
		out[m[1]] = true
	}
	if len(out) == 0 {
		t.Fatal("no collectors found in business.go")
	}
	return out
}

// lldTier3Metrics parses the LLD §11 Tier-3 table's metric names.
func lldTier3Metrics(t *testing.T) map[string]bool {
	t.Helper()
	lld := string(repoFile(t, "docs/lld/iam-lld-audit-log-service.md"))
	start := strings.Index(lld, "**Tier-3 (`iam_audit_log_*`):**")
	if start < 0 {
		t.Fatal("LLD §11 Tier-3 table not found")
	}
	end := strings.Index(lld[start:], "**Tracing & logging") // tolerate a "(rev N)" suffix on the next section marker
	if end < 0 {
		t.Fatal("LLD §11 Tier-3 table has no end marker (**Tracing & logging)")
	}
	out := map[string]bool{}
	for _, line := range strings.Split(lld[start:start+end], "\n") {
		if m := regexp.MustCompile("^\\| `(iam_audit_log_[a-z0-9_]+)").FindStringSubmatch(line); m != nil {
			out[m[1]] = true
		}
	}
	if len(out) < 10 {
		t.Fatalf("parsed only %d Tier-3 metrics from the LLD", len(out))
	}
	return out
}

// deprecatedMetrics lists metric-registry.yaml entries with status
// deprecated: still emitted during the compatibility period, but never read
// by a dashboard, alert, recording rule, SLO or HPA (migration steps 2-6 of
// the Enterprise Platform Observability Standard).
func deprecatedMetrics(t *testing.T) map[string]string {
	t.Helper()
	var reg struct {
		Metrics []struct {
			Name       string `yaml:"name"`
			Status     string `yaml:"status"`
			ReplacedBy string `yaml:"replaced_by"`
		} `yaml:"metrics"`
	}
	repoYAML(t, "deploy/observability/metric-registry.yaml", &reg)
	out := map[string]string{}
	for _, m := range reg.Metrics {
		if m.Status == "deprecated" {
			out[m.Name] = m.ReplacedBy
		}
	}
	return out
}

// LLD §11: every Tier-3 metric the LLD names is registered, and every
// iam_audit_log_* collector is in the LLD table (deprecated names are listed
// there too, marked deprecated).
func TestMetrics_LLDTier3Registered(t *testing.T) {
	code, spec := registeredMetrics(t), lldTier3Metrics(t)
	for name := range spec {
		if !code[name] {
			t.Errorf("LLD §11 metric %s is not registered in business.go", name)
		}
	}
	for name := range code {
		if strings.HasPrefix(name, "iam_audit_log_") && !spec[name] {
			t.Errorf("business.go registers %s, which is not in the LLD §11 Tier-3 table", name)
		}
	}
	for name := range deprecatedMetrics(t) {
		if !spec[name] {
			t.Errorf("deprecated metric %s must stay in the LLD §11 table (marked deprecated) until its sunset", name)
		}
	}
}

// libraryMetrics are metrics registered by shared libraries or the platform:
// the platform_* successors platform-gincommon and platform-events emit
// (metrics.LibraryRegistry, checked against the central Platform
// Observability Registry by TestRegistryLedger_MatchesPlatformRegistry) plus
// Prometheus' up and kube-state-metrics. The pre-standard names
// (http_requests_total, http_request_duration_seconds, events_consumed_total)
// were removed from the libraries and must not be read.
func libraryMetrics() map[string]bool {
	out := map[string]bool{
		"up":                     true,
		"kube_job_status_failed": true, // kube-state-metrics
		"kube_cronjob_status_last_successful_time": true,
	}
	for _, e := range metrics.LibraryRegistry {
		out[e.Name] = true
	}
	return out
}

// ruleExprs returns every PromQL expression in the observability artifacts:
// alerts, recording rules, SLOs, the dashboard and the prometheus-adapter
// rules, keyed "file: name".
func ruleExprs(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, f := range []string{"app-alerts.yml", "recording-rules.yml", "slo-rules.yml"} {
		var af struct {
			Groups []struct {
				Rules []struct {
					Alert  string `yaml:"alert"`
					Record string `yaml:"record"`
					Expr   string `yaml:"expr"`
				} `yaml:"rules"`
			} `yaml:"groups"`
		}
		repoYAML(t, "deploy/observability/"+f, &af)
		for _, g := range af.Groups {
			for _, r := range g.Rules {
				out[f+": "+r.Alert+r.Record] = r.Expr
			}
		}
	}
	var dash struct {
		Panels []struct {
			Title   string `json:"title"`
			Targets []struct {
				Expr string `json:"expr"`
			} `json:"targets"`
		} `json:"panels"`
		Templating struct {
			List []struct {
				Name  string `json:"name"`
				Query any    `json:"query"`
			} `json:"list"`
		} `json:"templating"`
	}
	if err := json.Unmarshal(repoFile(t, "deploy/observability/dashboard-audit-log.json"), &dash); err != nil {
		t.Fatalf("dashboard-audit-log.json: %v", err)
	}
	for _, p := range dash.Panels {
		for i, tg := range p.Targets {
			out[fmt.Sprintf("dashboard: %s #%d", p.Title, i)] = tg.Expr
		}
	}
	for _, v := range dash.Templating.List {
		if q, ok := v.Query.(string); ok && strings.Contains(q, "{") {
			out["dashboard var: "+v.Name] = q
		}
	}
	var adapter struct {
		Rules map[string][]struct {
			SeriesQuery string `yaml:"seriesQuery"`
		} `yaml:"rules"`
	}
	repoYAML(t, "deploy/observability/prometheus-adapter-rule.yaml", &adapter)
	for kind, rs := range adapter.Rules {
		for i, r := range rs {
			out[fmt.Sprintf("prometheus-adapter %s #%d", kind, i)] = r.SeriesQuery
		}
	}
	return out
}

// Every metric an artifact reads exists (a typo'd alert never fires), is a
// recording rule defined here, or is a known library/platform metric, and no
// artifact reads a deprecated metric.
func TestAlerts_ReferenceKnownMetrics(t *testing.T) {
	code, deprecated, library := registeredMetrics(t), deprecatedMetrics(t), libraryMetrics()
	exprs := ruleExprs(t)
	recorded := map[string]bool{}
	for k := range exprs {
		if strings.HasPrefix(k, "recording-rules.yml: ") || strings.HasPrefix(k, "slo-rules.yml: ") {
			recorded[strings.SplitN(k, ": ", 2)[1]] = true
		}
	}
	ident := regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_:]*)\{`)
	for where, expr := range exprs {
		ms := ident.FindAllStringSubmatch(expr, -1)
		bare := regexp.MustCompile(`\b((?:service|slo):[a-z0-9_:]+)\b`).FindAllStringSubmatch(expr, -1)
		if len(ms)+len(bare) == 0 {
			t.Errorf("%s: no metric selector found in %q", where, expr)
		}
		for _, m := range append(ms, bare...) {
			name := m[1]
			base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(name, "_bucket"), "_sum"), "_count")
			if r, dep := deprecated[base]; dep {
				t.Errorf("%s reads deprecated metric %s — use %s", where, base, r)
			}
			if !code[name] && !code[base] && !library[name] && !library[base] && !recorded[name] {
				t.Errorf("%s reads unknown metric %s", where, name)
			}
		}
	}
	if len(exprs) < 60 {
		t.Errorf("only %d expressions parsed across the observability artifacts", len(exprs))
	}
}

// The static rule files (alerts, recording rules, SLOs, in that order)
// equal the Helm PrometheusRule's groups once templating is stripped
// (release name iam-audit-log). Regenerate with scripts/gen-prometheusrule.py.
func TestAlerts_StaticMirrorMatchesHelm(t *testing.T) {
	tpl := string(repoFile(t, "deploy/helm/templates/prometheusrule.yaml"))
	i := strings.Index(tpl, "spec:\n  groups:\n")
	if i < 0 {
		t.Fatal("prometheusrule.yaml has no spec.groups")
	}
	body := strings.TrimSuffix(strings.TrimRight(tpl[i+len("spec:\n  groups:\n"):], "\n"), "{{- end }}")
	body = strings.NewReplacer(
		"{{`{{", "{{", "}}`}}", "}}",
		`{{ include "iam-audit-log.fullname" . | quote }}`, `"iam-audit-log"`,
		`{{ include "iam-audit-log.fullname" . }}`, "iam-audit-log",
	).Replace(body)
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		lines = append(lines, strings.TrimPrefix(l, "  "))
	}
	var helm, static any
	if err := yaml.Unmarshal([]byte(strings.Join(lines, "\n")), &helm); err != nil {
		t.Fatalf("parse stripped helm groups: %v", err)
	}
	var all []any
	for _, name := range []string{"app-alerts.yml", "recording-rules.yml", "slo-rules.yml"} {
		var f map[string]any
		repoYAML(t, "deploy/observability/"+name, &f)
		gs, _ := f["groups"].([]any)
		all = append(all, gs...)
	}
	static = all
	if !reflect.DeepEqual(helm, static) {
		t.Error("deploy/observability/{app-alerts,recording-rules,slo-rules}.yml have drifted from deploy/helm/templates/prometheusrule.yaml — run scripts/gen-prometheusrule.py")
	}
	if !strings.Contains(tpl, "{{- if .Values.prometheusRule.enabled }}") {
		t.Error("PrometheusRule must be gated by .Values.prometheusRule.enabled")
	}
}

// logDenylist: fields that could carry audit payload or PII. Logs carry IDs
// only; the durable record is the store, not the log (LLD §11).
var logDenylist = map[string]bool{
	"metadata": true, "payload": true, "body": true, "email": true, "user_agent": true,
	"ip_address": true, "actor_display": true, "attempted_username": true, "display": true,
}

var logMethods = map[string]bool{
	"Info": true, "Warn": true, "Error": true, "Debug": true,
	"InfoContext": true, "WarnContext": true, "ErrorContext": true, "DebugContext": true,
}

// No log call in production code names a payload/PII field, whether as a
// map[string]any key or as a slog-style key/value argument.
func TestLogHygiene_NoPayloadFields(t *testing.T) {
	root := filepath.Join("..", "..")
	var violations []string
	calls := 0
	for _, dir := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !logMethods[sel.Sel.Name] {
					return true
				}
				calls++
				check := func(lit *ast.BasicLit) {
					if lit.Kind != token.STRING {
						return
					}
					if v, err := strconv.Unquote(lit.Value); err == nil && logDenylist[v] {
						violations = append(violations, fset.Position(lit.Pos()).String()+": log field "+strconv.Quote(v))
					}
				}
				for _, arg := range call.Args {
					switch a := arg.(type) {
					case *ast.BasicLit: // slog-style key
						check(a)
					case *ast.CompositeLit: // map[string]any{...}
						for _, el := range a.Elts {
							if kv, ok := el.(*ast.KeyValueExpr); ok {
								if k, ok := kv.Key.(*ast.BasicLit); ok {
									check(k)
								}
							}
						}
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls < 20 {
		t.Fatalf("only %d log calls found — the walker is not seeing the code", calls)
	}
	sort.Strings(violations)
	for _, v := range violations {
		t.Error(v)
	}
}

// Every alert carries a runbook_url Alertmanager can open: an absolute link
// into this repository's main branch whose file exists and whose anchor is a
// real heading there (GitHub heading slugs).
func TestAlerts_RunbookURLsResolve(t *testing.T) {
	const base = "https://github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/blob/main/"
	slug := func(h string) string {
		s := strings.ToLower(strings.TrimSpace(h))
		s = regexp.MustCompile(`[^\w\- ]`).ReplaceAllString(s, "")
		return strings.ReplaceAll(s, " ", "-")
	}
	anchors := map[string]map[string]bool{}
	headings := func(path string) map[string]bool {
		if a, ok := anchors[path]; ok {
			return a
		}
		a := map[string]bool{}
		for _, line := range strings.Split(string(repoFile(t, path)), "\n") {
			if m := regexp.MustCompile(`^#{1,6} (.+)$`).FindStringSubmatch(line); m != nil {
				a[slug(m[1])] = true
			}
		}
		anchors[path] = a
		return a
	}
	type rules struct {
		Groups []struct {
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	n := 0
	for _, f := range []string{"deploy/observability/app-alerts.yml", "deploy/observability/slo-rules.yml"} {
		var r rules
		repoYAML(t, f, &r)
		for _, g := range r.Groups {
			for _, rule := range g.Rules {
				if rule.Alert == "" {
					continue
				}
				n++
				u := rule.Annotations["runbook_url"]
				path, anchor, ok := strings.Cut(strings.TrimPrefix(u, base), "#")
				if !strings.HasPrefix(u, base) || !ok {
					t.Errorf("%s: runbook_url %q is not an absolute %s…#anchor link", rule.Alert, u, base)
					continue
				}
				if !headings(path)[anchor] {
					t.Errorf("%s: runbook_url anchor #%s is not a heading in %s", rule.Alert, anchor, path)
				}
			}
		}
	}
	if n == 0 {
		t.Fatal("no alerts parsed")
	}
}
