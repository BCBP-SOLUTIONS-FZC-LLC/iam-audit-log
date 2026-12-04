package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const (
	tA   = "11111111-1111-1111-1111-111111111111"
	uid  = "7f3c2d1e-9a8b-4c5d-8e7f-0a1b2c3d4e5f"
	opID = "22222222-2222-2222-2222-222222222222"
)

var t0 = time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)

func ev(topic, typ, actor string, payload string) BusEvent {
	return BusEvent{ID: "0190a1b2-0000-7000-8000-000000000001", Type: typ, Source: "producer", Topic: topic,
		TenantID: tA, Actor: actor, Time: t0, Payload: json.RawMessage(payload)}
}

func meta(t *testing.T, e AuditEntry) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(e.Metadata, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// D-8 rule 1 + AL-D11 (iam-event-consumer shapes): the envelope actor is
// always the sentinel; the principal is data.user_id; an unresolvable user
// is anonymous with the claimed username kept only in metadata.
func TestBuildBusEntry_AuthActors_D8_ALD11(t *testing.T) {
	ok := ev(TopicAuth, "LoginSuccess", IAMSystemActorID, `{"user_id":"`+uid+`","realm":"trial","ip_address":"203.0.113.7"}`)
	ok.IPAddress = "203.0.113.7"
	e, known, err := BuildBusEntry(ok, 8192, t0)
	if err != nil || !known {
		t.Fatal(err)
	}
	if e.Actor != (ActorRef{Type: ActorUser, ID: uid}) || e.EntryType != "auth.login.success" || e.RetentionTier != TierAccess90d {
		t.Errorf("entry = %+v", e)
	}
	if e.Target == nil || e.Target.Type != "user" || e.IPAddress != "203.0.113.7" || e.Action != "success" {
		t.Errorf("target/ip/action = %+v %s %s", e.Target, e.IPAddress, e.Action)
	}

	fail := ev(TopicAuth, "LoginFailure", IAMSystemActorID, `{"attempted_username":"mallory@x","error":"user_not_found"}`)
	e, _, _ = BuildBusEntry(fail, 8192, t0)
	if e.Actor != (ActorRef{Type: ActorAnonymous}) || e.Actor.Display != "" {
		t.Errorf("unknown-user LoginFailure must be anonymous with no id/display: %+v", e.Actor)
	}
	if meta(t, e)["attempted_username"] != "mallory@x" || e.RetentionTier != TierCompliance7y {
		t.Errorf("claimed identity must stay in metadata: %s", e.Metadata)
	}

	viaSubject := ev(TopicAuth, "MFAReset", IAMSystemActorID, `{}`)
	viaSubject.Subject = uid
	e, _, _ = BuildBusEntry(viaSubject, 8192, t0)
	if e.Actor.ID != uid {
		t.Errorf("subject fallback: %+v", e.Actor)
	}
}

// D-8 rules 2–4 across the producers' actor spellings.
func TestBuildBusEntry_ActorSpellings_D8(t *testing.T) {
	sys := ActorRef{Type: ActorIAMSystem, ID: IAMSystemActorID}
	cases := []struct {
		name, actor, ip string
		want            ActorRef
		unattributed    bool
	}{
		{"user-profile/O&M/delegation", "iam-system", "", sys, false},
		{"event-consumer/RP/token-service sentinel", IAMSystemActorID, "", sys, false},
		{"O&M nil uuid", NilUUID, "", sys, false},
		{"operator uuid", strings.ToUpper(opID), "", ActorRef{Type: ActorUser, ID: opID}, false},
		{"RP absent actor", "", "", sys, true},
		{"unknown label", "some-bot", "", sys, true},
		{"cron ip sentinel", "iam-system", "system", sys, false},
	}
	for _, tc := range cases {
		b := ev(TopicDelegation, "DelegationEnded", tc.actor, `{"delegation_id":"d-1"}`)
		b.IPAddress = tc.ip
		b.UserAgent = "iam-delegation/delegation-expiry-cron"
		e, _, err := BuildBusEntry(b, 8192, t0)
		if err != nil {
			t.Fatal(err)
		}
		if e.Actor != tc.want {
			t.Errorf("%s: actor = %+v", tc.name, e.Actor)
		}
		m := meta(t, e)
		if _, got := m[MarkerActorUnattributed]; got != tc.unattributed {
			t.Errorf("%s: unattributed marker = %v", tc.name, got)
		}
		if tc.ip == "system" && (e.IPAddress != "" || e.UserAgent != "iam-delegation/delegation-expiry-cron") {
			t.Errorf("§10.3 cron sentinel: ip must be NULL and user_agent kept: %q %q", e.IPAddress, e.UserAgent)
		}
	}
	unknownLabel, _, _ := BuildBusEntry(ev(TopicTenant, "TenantSuspended", "some-bot", `{}`), 8192, t0)
	if meta(t, unknownLabel)[MarkerActorRaw] != "some-bot" {
		t.Error("the raw unrecognized actor label must be preserved")
	}
}

// D-8 targets per topic.
func TestBuildBusEntry_Targets_D8(t *testing.T) {
	cases := []struct {
		topic, typ, payload, wantType, wantID string
	}{
		{TopicMembership, "DepartmentMembershipGranted", `{"user_id":"` + uid + `"}`, "user", uid},
		{TopicMembership, "TenderAssigneeOverridden", `{"tender_id":"t-9","user_id":"` + uid + `"}`, "tender", "t-9"},
		{TopicMembership, "TenantSeatOverageStarted", `{}`, "tenant", tA},
		// A tenant.* membership event names its tenant when the payload carries one.
		{TopicMembership, "TenantStateChanged", `{"tenant_id":"t-other"}`, "tenant", "t-other"},
		{TopicTenant, "TenantCreated", `{"tenant_id":"` + tA + `","plan":"pro"}`, "tenant", tA},
		{TopicBilling, "TenantPlanChanged", `{}`, "tenant", tA},
		{TopicUsage, "TenantQuotaWarning", `{}`, "tenant", tA},
		{TopicUser, "UserDeleted", `{"user_id":"` + uid + `"}`, "user", uid},
		{TopicDelegation, "DelegationStarted", `{"delegation_id":"d-1"}`, "delegation", "d-1"},
		{TopicServiceAccount, "ServiceAccountRevoked", `{"principal_id":"p-1"}`, "service_account", "p-1"},
		{TopicTender, "TenderSectionApproved", `{"tender_id":"t-1","signature_hash":"ab"}`, "tender", "t-1"},
		{TopicWFWorkflow, "workflow.task.created", `{"task_id":"k-1","workflow_instance_id":"i-1"}`, "workflow_task", "k-1"},
		{TopicWFWorkflow, "workflow.instance.finished", `{"workflow_instance_id":"i-1"}`, "workflow_instance", "i-1"},
		{TopicWFTemplate, "workflow.template.published", `{"workflow_id":"w-1"}`, "workflow_template", "w-1"},
	}
	for _, tc := range cases {
		e, _, err := BuildBusEntry(ev(tc.topic, tc.typ, "iam-system", tc.payload), 8192, t0)
		if err != nil {
			t.Fatal(err)
		}
		if e.Target == nil || e.Target.Type != tc.wantType || e.Target.ID != tc.wantID {
			t.Errorf("%s/%s: target = %+v, want %s/%s", tc.topic, tc.typ, e.Target, tc.wantType, tc.wantID)
		}
	}
	noTarget, _, _ := BuildBusEntry(ev(TopicAuth, "LoginFailure", IAMSystemActorID, `{}`), 8192, t0)
	if noTarget.Target != nil {
		t.Errorf("no resolvable user → no target: %+v", noTarget.Target)
	}
	// A delegation event without its id, and with no subject, has no target.
	noDelegation, _, _ := BuildBusEntry(ev(TopicDelegation, "DelegationStarted", "iam-system", `{}`), 8192, t0)
	if noDelegation.Target != nil {
		t.Errorf("delegation without delegation_id or subject → no target: %+v", noDelegation.Target)
	}
	withSubject := ev("some.topic", "X", "iam-system", `{}`)
	withSubject.Subject = "instances/1"
	e, _, _ := BuildBusEntry(withSubject, 8192, t0)
	if e.Target == nil || e.Target.Type != "subject" {
		t.Errorf("unmapped topic falls back to subject: %+v", e.Target)
	}
}

// AL-INV-5 provenance + AL-EVT-4 unknown fail-safe + AL-EVT-5 id untouched.
func TestBuildBusEntry_ProvenanceAndUnknown_ALINV5_ALEVT4(t *testing.T) {
	b := ev(TopicMembership, "BrandNewEvent", "iam-system", `{"x":1}`)
	b.Source, b.TraceID = "iam-org-membership-reconciler", "4bf92f3577b34da6a3ce929d0e0e4736"
	e, known, err := BuildBusEntry(b, 8192, t0)
	if err != nil || known {
		t.Fatalf("known=%v err=%v", known, err)
	}
	if e.EntryType != "membership.unknown" || e.RetentionTier != TierSecurity3y || e.Action != "unknown" {
		t.Errorf("unknown classification = %+v", e)
	}
	if e.SourceService != b.Source || e.SourceTopic != TopicMembership || e.SourceEventType != "BrandNewEvent" ||
		e.SourceEventID != b.ID || e.IngestMode != IngestBus || e.TraceID != b.TraceID {
		t.Errorf("provenance = %+v", e)
	}
}

// D-9: an oversized payload is persisted as a truncation marker, never dropped.
func TestBuildBusEntry_OversizedPayloadTruncated_D9(t *testing.T) {
	big := `{"blob":"` + strings.Repeat("x", 9000) + `"}`
	e, _, err := BuildBusEntry(ev(TopicTenant, "TenantSuspended", "", big), 8192, t0)
	if err != nil {
		t.Fatal(err)
	}
	m := meta(t, e)
	if m[MarkerTruncated] != true || m["_original_bytes"].(float64) != float64(len(big)) || len(m["_sha256"].(string)) != 64 {
		t.Errorf("truncation marker = %v", m)
	}
	if m[MarkerActorUnattributed] != true {
		t.Error("markers survive truncation")
	}
	if len(e.Metadata) > 8192 {
		t.Error("metadata must fit the cap")
	}
}

func TestBuildBusEntry_EdgeCases(t *testing.T) {
	if _, _, err := BuildBusEntry(BusEvent{TenantID: tA}, 8192, t0); err == nil {
		t.Error("missing id must fail")
	}
	for _, tenant := range []string{"", "system", "tenants/x"} {
		b := ev(TopicTenant, "TenantCreated", "", `{}`)
		b.TenantID = tenant
		if _, _, err := BuildBusEntry(b, 8192, t0); err == nil {
			t.Errorf("tenant %q must fail (cannot be stored)", tenant)
		}
	}
	zero := ev(TopicUser, "UserUpdated", "iam-system", `[1,2]`)
	zero.Time = time.Time{}
	zero.IPAddress = "not-an-ip"
	now := t0.Add(time.Hour)
	e, _, err := BuildBusEntry(zero, 8192, now)
	if err != nil {
		t.Fatal(err)
	}
	m := meta(t, e)
	if !e.OccurredAt.Equal(now) || m[MarkerOccurredAtMissing] != true {
		t.Errorf("missing time → receipt time + marker: %v %v", e.OccurredAt, m)
	}
	if e.IPAddress != "" || m[MarkerIPRaw] != "not-an-ip" {
		t.Errorf("invalid ip → NULL + raw marker")
	}
	if _, ok := m["_payload"]; !ok {
		t.Error("a non-object payload is wrapped, not lost")
	}
	empty, _, _ := BuildBusEntry(ev(TopicUser, "UserUpdated", "iam-system", ``), 8192, t0)
	if string(empty.Metadata) != "{}" {
		t.Errorf("empty payload → {} got %s", empty.Metadata)
	}
	noSrc := ev(TopicUser, "", "iam-system", `{}`)
	noSrc.Source = ""
	e, _, _ = BuildBusEntry(noSrc, 8192, t0)
	if e.SourceService != "unknown" || e.SourceEventType != "unknown" {
		t.Errorf("NOT NULL provenance defaults: %+v", e)
	}
	if actionFor("nodot") != "nodot" {
		t.Error("actionFor")
	}
}

// TestBuildBusEntry_CommercialSources_CD17 verifies that events from the
// three agreed Commercial envelope sources (CD-17, Commercial HLD §9.3) are:
//   - accepted without error
//   - stored verbatim as SourceService (no allow-list rewrite)
//   - classified by topic+type, not by source
//   - actor-derived by the envelope actor field, not by source
func TestBuildBusEntry_CommercialSources_CD17(t *testing.T) {
	cases := []struct {
		source    string
		topic     string
		typ       string
		actor     string
		wantEntry string
		wantActor ActorType
	}{
		{
			source:    CommercialSourceBilling,
			topic:     TopicBilling,
			typ:       "TenantPlanChanged",
			actor:     CommercialSystemActorID,
			wantEntry: "tenant.plan_changed",
			wantActor: ActorServiceAccount,
		},
		{
			source:    CommercialSourceUsageMetering,
			topic:     TopicUsage,
			typ:       "TenantQuotaWarning",
			actor:     "commercial-system",
			wantEntry: "usage.quota.warning",
			wantActor: ActorServiceAccount,
		},
		{
			source:    CommercialSourceEntitlements,
			topic:     TopicEntitlement,
			typ:       "tenant_entitlements_changed",
			actor:     opID,
			wantEntry: "entitlement.tenant_changed",
			wantActor: ActorUser,
		},
	}
	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			b := ev(tc.topic, tc.typ, tc.actor, `{}`)
			b.Source = tc.source
			e, known, err := BuildBusEntry(b, 8192, t0)
			if err != nil {
				t.Fatalf("BuildBusEntry: %v", err)
			}
			if !known {
				t.Errorf("event type %s should be known in taxonomy", tc.typ)
			}
			// SourceService stored verbatim — CD-17 agreed name must survive.
			if e.SourceService != tc.source {
				t.Errorf("SourceService = %q, want %q", e.SourceService, tc.source)
			}
			// Classification is by topic+type, not source.
			if e.EntryType != tc.wantEntry {
				t.Errorf("EntryType = %q, want %q", e.EntryType, tc.wantEntry)
			}
			// Actor derivation is by envelope actor field, not source.
			if e.Actor.Type != tc.wantActor {
				t.Errorf("Actor.Type = %q, want %q", e.Actor.Type, tc.wantActor)
			}
		})
	}
}

// D-30 (LLD §10.3, D-25; Billing hand-off AU-1): a Commercial producer's
// automated event carries the commercial-system sentinel (…00c1, or the
// literal label sent before Billing LLD rev 0.65) with ip "system". It is
// stored as {service_account, …00c1} with a NULL ip, the same actor AL-5
// records for that producer; an IAM cron envelope stays iam_system.
func TestBuildBusEntry_CommercialSystemActor_D30(t *testing.T) {
	svc := ActorRef{Type: ActorServiceAccount, ID: CommercialSystemActorID}
	sys := ActorRef{Type: ActorIAMSystem, ID: IAMSystemActorID}
	cases := []struct {
		name, topic, typ, actor, ip, ua string
		want                            ActorRef
	}{
		{"billing sentinel", TopicBilling, "TenantPaymentPastDue", CommercialSystemActorID, "system", "commercial-billing/job:dunning", svc},
		{"billing sentinel upper case", TopicBilling, "TenantPaymentPastDue", strings.ToUpper(CommercialSystemActorID), "system", "commercial-billing/webhook", svc},
		{"billing legacy label", TopicBilling, "TenantPaymentPastDue", "commercial-system", "system", "commercial-billing/webhook", svc},
		{"sentinel without cron ip", TopicUsage, "TenantQuotaWarning", CommercialSystemActorID, "", "", svc},
		{"IAM cron label", TopicDelegation, "DelegationEnded", "iam-system", "system", "iam-delegation/delegation-expiry-cron", sys},
		{"IAM cron sentinel", TopicTenant, "TenantSuspended", IAMSystemActorID, "system", "iam-realm-provisioner/job", sys},
	}
	for _, tc := range cases {
		b := ev(tc.topic, tc.typ, tc.actor, `{}`)
		b.IPAddress, b.UserAgent = tc.ip, tc.ua
		e, known, err := BuildBusEntry(b, 8192, t0)
		if err != nil || !known {
			t.Fatalf("%s: known=%v err=%v", tc.name, known, err)
		}
		if e.Actor != tc.want {
			t.Errorf("%s: actor = %+v, want %+v", tc.name, e.Actor, tc.want)
		}
		if err := e.Actor.Validate(); err != nil {
			t.Errorf("%s: actor invalid: %v", tc.name, err)
		}
		if e.IPAddress != "" || e.UserAgent != tc.ua {
			t.Errorf("%s: ip must be NULL and user_agent kept: %q %q", tc.name, e.IPAddress, e.UserAgent)
		}
		if _, got := meta(t, e)[MarkerActorUnattributed]; got {
			t.Errorf("%s: a recognized system actor is not unattributed", tc.name)
		}
	}
}

// BL-OQ-23: Billing's add-on refund (reason "refund", negative delta) is
// stored as billing.token_addon.refunded with action "refunded"; a purchase
// stays billing.token_addon.purchased.
func TestBuildBusEntry_TokenAddOnRefund_BLOQ23(t *testing.T) {
	refund := ev(TopicBilling, "TenantQuotaAddOnChanged", uid,
		`{"tenant_id":"`+tA+`","resource":"llm_tokens","delta":-5000000,"reason":"refund","billing_ref":"0193a8f0-1c2d-7e3f-9a4b-5c6d7e8f9a0c","purchase_ref":"0193a8f0-1c2d-7e3f-9a4b-5c6d7e8f9a0b"}`)
	e, known, err := BuildBusEntry(refund, 8192, t0)
	if err != nil || !known {
		t.Fatalf("known=%v err=%v", known, err)
	}
	if e.EntryType != "billing.token_addon.refunded" || e.Action != "refunded" || e.RetentionTier != TierSecurity3y {
		t.Errorf("refund → (%s,%s,%s)", e.EntryType, e.Action, e.RetentionTier)
	}
	if e.SourceEventType != "TenantQuotaAddOnChanged" {
		t.Errorf("source_event_type %q must stay verbatim (AL-INV-5)", e.SourceEventType)
	}
	if m := meta(t, e); m["purchase_ref"] != "0193a8f0-1c2d-7e3f-9a4b-5c6d7e8f9a0b" {
		t.Errorf("metadata lost purchase_ref: %v", m)
	}

	padded := ev(TopicBilling, "TenantQuotaAddOnChanged", uid, `{"tenant_id":"`+tA+`","reason":" refund "}`)
	if e, _, _ = BuildBusEntry(padded, 8192, t0); e.EntryType != "billing.token_addon.refunded" {
		t.Errorf("a padded reason must still classify as a refund (AU-3), got %s", e.EntryType)
	}

	purchase := ev(TopicBilling, "TenantQuotaAddOnChanged", uid,
		`{"tenant_id":"`+tA+`","resource":"llm_tokens","delta":5000000,"reason":"purchase","billing_ref":"0193a8f0-1c2d-7e3f-9a4b-5c6d7e8f9a0b"}`)
	e, _, _ = BuildBusEntry(purchase, 8192, t0)
	if e.EntryType != "billing.token_addon.purchased" {
		t.Errorf("purchase → %s", e.EntryType)
	}
}

func TestBuildBusEntry_UserTargetIDLowercased(t *testing.T) {
	up := strings.ToUpper(uid)
	e, _, err := BuildBusEntry(ev(TopicUser, "UserDeleted", "iam-system", `{"user_id":"`+up+`"}`), 8192, t0)
	if err != nil || e.Target == nil || e.Target.ID != uid {
		t.Fatalf("target = %+v err = %v", e.Target, err)
	}
	b := ev(TopicUser, "UserDeleted", "iam-system", `{}`)
	b.Subject = up
	e, _, _ = BuildBusEntry(b, 8192, t0)
	if e.Target == nil || e.Target.ID != uid {
		t.Fatalf("subject-derived target = %+v", e.Target)
	}
	o := ev("other.events", "Thing", "iam-system", `{}`)
	o.Subject = up
	e, _, _ = BuildBusEntry(o, 8192, t0)
	if e.Target == nil || e.Target.Type != "subject" || e.Target.ID != uid {
		t.Fatalf("subject target = %+v", e.Target)
	}
}

func TestBuildBusEntry_SanitisesNULAndLongFields(t *testing.T) {
	b := ev(TopicUser, "UserUpdated", "iam-system", `{"user_id":"`+uid+`","note":"a\u0000b","n":["x\u0000"]}`)
	b.UserAgent = "ua\x00" + strings.Repeat("é", 400)
	b.TraceID = strings.Repeat("t", 500)
	b.Source = "svc\x00"
	e, _, err := BuildBusEntry(b, 8192, t0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsRune(e.UserAgent, 0) || len(e.UserAgent) > MaxUserAgentLen || !utf8.ValidString(e.UserAgent) {
		t.Errorf("user agent not sanitized: %d bytes", len(e.UserAgent))
	}
	if len(e.TraceID) != MaxTraceIDLen || e.SourceService != "svc" {
		t.Errorf("trace/source = %d / %q", len(e.TraceID), e.SourceService)
	}
	if strings.Contains(string(e.Metadata), `\u0000`) {
		t.Errorf("metadata still has NUL: %s", e.Metadata)
	}
	m := meta(t, e)
	if m["note"] != "ab" || m[MarkerSanitized] != true {
		t.Errorf("metadata = %v", m)
	}
}
