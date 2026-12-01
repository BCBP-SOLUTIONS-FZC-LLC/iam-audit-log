package unit_test

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/config"
	"github.com/BCBP-SOLUTIONS-FZC-LLC/iam-audit-log/internal/core/domain"
)

func catalogNames() []string {
	var out []string
	for _, q := range config.InboundQueues() {
		out = append(out, q.Name)
	}
	sort.Strings(out)
	return out
}

func assertSameSet(t *testing.T, where string, got []string) {
	t.Helper()
	sort.Strings(got)
	want := catalogNames()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("%s queues drift from config.InboundQueues (LLD §7.1):\n got  %v\n want %v", where, got, want)
	}
}

// LLD §7.1 / §25: the frozen 12-queue catalog, consumer discriminators, and
// env var names.
func TestQueueCatalog_FrozenLLDValues(t *testing.T) {
	qs := config.InboundQueues()
	if len(qs) != 12 {
		t.Fatalf("got %d queues, LLD §7.1 has 12", len(qs))
	}
	seen := map[string]bool{}
	for _, q := range qs {
		if !strings.HasSuffix(q.Name, "-audit-q") {
			t.Errorf("%s: queue names follow <topic-short>-audit-q (HLD §9.1)", q.Name)
		}
		want := strings.ToUpper(strings.ReplaceAll(strings.TrimSuffix(q.Name, "-q"), "-", "_")) + "_QUEUE_URL"
		if q.EnvVar != want {
			t.Errorf("%s: env var %s, want %s (LLD §12)", q.Name, q.EnvVar, want)
		}
		if seen[q.Consumer] {
			t.Errorf("duplicate consumer discriminator %s", q.Consumer)
		}
		seen[q.Consumer] = true
	}
}

// The AsyncAPI contract declares exactly one channel per catalog queue.
func TestQueueCatalog_MatchesAsyncAPI(t *testing.T) {
	var spec struct {
		Channels map[string]struct {
			Address string `yaml:"address"`
		} `yaml:"channels"`
	}
	repoYAML(t, "api/asyncapi.yaml", &spec)
	var got []string
	for _, ch := range spec.Channels {
		got = append(got, ch.Address)
	}
	assertSameSet(t, "api/asyncapi.yaml", got)
}

// The dev topology script provisions exactly the catalog queues.
func TestQueueCatalog_MatchesInitFloci(t *testing.T) {
	re := regexp.MustCompile(`(?m)^[a-z0-9-]+:([a-z0-9-]+-audit-q):[A-Z_]+$`)
	var got []string
	for _, m := range re.FindAllStringSubmatch(string(repoFile(t, "scripts/init-floci.sh")), -1) {
		got = append(got, m[1])
	}
	assertSameSet(t, "scripts/init-floci.sh", got)
}

// AL-EVT-2 / D-33: every subscription is catch-all except usage-audit-q, and a
// filtered queue's EventType list is exactly the types the §7.1 taxonomy maps
// on its topic. A new mapped type therefore fails here until the filter (and
// the platform Terraform subscription) admits it, and an unmapped type such
// as UsagePeriodClosed can never be let through by accident.
func TestQueueCatalog_FilterPolicies_D33(t *testing.T) {
	mapped := map[string][]string{}
	for _, m := range domain.BusMappings() {
		mapped[m.Topic] = append(mapped[m.Topic], m.SourceEventType)
	}
	var filtered []string
	for _, q := range config.InboundQueues() {
		if q.FilterEventTypes == nil {
			if q.FilterPolicy() != "" {
				t.Errorf("%s: catch-all queue has a filter policy", q.Name)
			}
			continue
		}
		filtered = append(filtered, q.Name)
		got := append([]string(nil), q.FilterEventTypes...)
		want := append([]string(nil), mapped[q.Topic]...)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s filter %v != types mapped on %s %v", q.Name, got, q.Topic, want)
		}
		var pol map[string][]string
		if err := json.Unmarshal([]byte(q.FilterPolicy()), &pol); err != nil || len(pol) != 1 || len(pol["EventType"]) != len(q.FilterEventTypes) {
			t.Errorf("%s: malformed filter policy %q (%v)", q.Name, q.FilterPolicy(), err)
		}
	}
	if strings.Join(filtered, ",") != "usage-audit-q" {
		t.Errorf("filtered queues = %v; only usage-audit-q may carry a filter (D-33), the rest are catch-all (AL-EVT-2)", filtered)
	}
}

// The dev topology script applies exactly the catalog's filter policies.
func TestQueueCatalog_InitFlociFilterPolicies(t *testing.T) {
	re := regexp.MustCompile(`(?m)^\s+([a-z0-9-]+-audit-q)\) echo '(\{.*\})' ;;$`)
	got := map[string]string{}
	for _, m := range re.FindAllStringSubmatch(string(repoFile(t, "scripts/init-floci.sh")), -1) {
		got[m[1]] = m[2]
	}
	want := map[string]string{}
	for _, q := range config.InboundQueues() {
		if p := q.FilterPolicy(); p != "" {
			want[q.Name] = p
		}
	}
	if len(got) != len(want) {
		t.Fatalf("scripts/init-floci.sh filter policies %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("scripts/init-floci.sh %s policy %q, want %q", k, got[k], v)
		}
	}
}

// The IRSA policy grants consume on exactly the catalog queues.
func TestQueueCatalog_MatchesIAMPolicy(t *testing.T) {
	var policy struct {
		Statement []struct {
			Sid      string   `json:"Sid"`
			Resource []string `json:"Resource"`
		} `json:"Statement"`
	}
	if err := json.Unmarshal(repoFile(t, "deploy/iam/policy.json"), &policy); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range policy.Statement {
		if s.Sid != "ConsumeAuditQueues" {
			continue
		}
		for _, r := range s.Resource {
			got = append(got, r[strings.LastIndex(r, ":")+1:])
		}
	}
	assertSameSet(t, "deploy/iam/policy.json", got)
}

// Every queue URL env var is wired in Helm (serverEnv) and .env-example.
func TestQueueCatalog_EnvVarsWiredEverywhere(t *testing.T) {
	var values struct {
		ServerEnv map[string]string `yaml:"serverEnv"`
	}
	repoYAML(t, "deploy/helm/values.yaml", &values)
	example := string(repoFile(t, ".env-example"))
	for _, q := range config.InboundQueues() {
		if _, ok := values.ServerEnv[q.EnvVar]; !ok {
			t.Errorf("deploy/helm/values.yaml serverEnv missing %s", q.EnvVar)
		}
		if !strings.Contains(example, "\n"+q.EnvVar+"=") {
			t.Errorf(".env-example missing %s", q.EnvVar)
		}
	}
}
