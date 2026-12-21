package domain

import "testing"

// lldTable is LLD §7.1's taxonomy table, transcribed row by row. Every
// consumed (topic, source_event_type) must map to exactly this entry_type
// and tier (AL-D2, AL-D3; closes EC-Q3).
var lldTable = []struct {
	topic, sourceType, entryType string
	tier                         RetentionTier
}{
	{TopicAuth, "LoginSuccess", "auth.login.success", TierAccess90d},
	{TopicAuth, "LoginFailure", "auth.login.failure", TierCompliance7y},
	{TopicAuth, "PasswordReset", "auth.password.reset", TierCompliance7y},
	{TopicAuth, "MFAEnrolled", "auth.mfa.enrolled", TierCompliance7y},
	{TopicAuth, "MFAReset", "auth.mfa.reset", TierCompliance7y},
	{TopicAuth, "EmailVerified", "auth.email.verified", TierAccess90d},
	{TopicUser, "UserProvisioned", "user.provisioned", TierSecurity3y},
	{TopicUser, "UserUpdated", "user.updated", TierSecurity3y},
	{TopicUser, "UserStatusChanged", "user.status.changed", TierSecurity3y},
	{TopicUser, "UserAvailabilityChanged", "user.availability.changed", TierAccess90d},
	{TopicUser, "UserDeleted", "user.deleted", TierSecurity3y},
	{TopicMembership, "DepartmentMembershipGranted", "membership.department.granted", TierCompliance7y},
	{TopicMembership, "DepartmentMembershipRevoked", "membership.department.revoked", TierCompliance7y},
	{TopicMembership, "DepartmentMembershipLevelChanged", "membership.department.level_changed", TierCompliance7y},
	{TopicMembership, "TenantRoleGranted", "membership.role.granted", TierCompliance7y},
	{TopicMembership, "TenantRoleRevoked", "membership.role.revoked", TierCompliance7y},
	{TopicMembership, "MembershipRevoked", "membership.revoked", TierCompliance7y},
	{TopicMembership, "TenantMembershipsPurged", "membership.purged", TierCompliance7y},
	{TopicMembership, "TenderAssigneeOverridden", "tender.assignee.overridden", TierCompliance7y},
	{TopicMembership, "MFAReset", "auth.mfa.reset", TierCompliance7y},
	{TopicMembership, "TenantStateChanged", "tenant.state.changed", TierSecurity3y},
	{TopicMembership, "TenantSeatOverageStarted", "tenant.seat_overage.started", TierSecurity3y},
	{TopicMembership, "TenantSeatOverageResolved", "tenant.seat_overage.resolved", TierSecurity3y},
	{TopicTenant, "TenantCreated", "tenant.created", TierSecurity3y},
	{TopicTenant, "TrialStarted", "tenant.trial_started", TierSecurity3y},
	{TopicTenant, "TenantIdentityProvisioned", "tenant.identity_provisioned", TierSecurity3y},
	{TopicTenant, "TenantRealmReady", "tenant.realm_ready", TierSecurity3y},
	{TopicTenant, "TenantConverted", "tenant.converted", TierSecurity3y},
	{TopicTenant, "DirectPaidSignup", "tenant.direct_paid_signup", TierSecurity3y},
	{TopicTenant, "TrialExpired", "tenant.trial_expired", TierSecurity3y},
	{TopicTenant, "TrialReactivated", "tenant.trial_reactivated", TierSecurity3y},
	{TopicTenant, "TenantSuspended", "tenant.suspended", TierSecurity3y},
	{TopicTenant, "TenantOffboarded", "tenant.offboarded", TierSecurity3y},
	{TopicTenant, "TenantReactivated", "tenant.reactivated", TierSecurity3y},
	{TopicDelegation, "DelegationStarted", "delegation.started", TierSecurity3y},
	{TopicDelegation, "DelegationEnded", "delegation.ended", TierSecurity3y},
	{TopicDelegation, "DelegationReviewRequested", "delegation.review_requested", TierSecurity3y},
	{TopicDelegation, "DelegationEscalationRequested", "delegation.escalation_requested", TierSecurity3y},
	{TopicServiceAccount, "ServiceAccountRegistered", "serviceaccount.registered", TierCompliance7y},
	{TopicServiceAccount, "ServiceAccountCredentialIssued", "serviceaccount.credential.issued", TierCompliance7y},
	{TopicServiceAccount, "ServiceAccountCredentialRotated", "serviceaccount.credential.rotated", TierCompliance7y},
	{TopicServiceAccount, "ServiceAccountCredentialRevoked", "serviceaccount.credential.revoked", TierCompliance7y},
	{TopicServiceAccount, "ServiceAccountRevoked", "serviceaccount.revoked", TierCompliance7y},
	{TopicTender, "TenderSectionApproved", "tender.section.approved", TierCompliance7y},
	{TopicTender, "TenderAccessGranted", "tender.access.granted", TierCompliance7y},
	{TopicTender, "TenderRestricted", "tender.restricted", TierCompliance7y},
	{TopicTender, "TenderAccessRevoked", "tender.access.revoked", TierCompliance7y},
	{TopicTender, "TenderDeliverableApproved", "tender.deliverable.approved", TierCompliance7y},
	{TopicTender, "TenderSubmissionIssued", "tender.submission.issued", TierCompliance7y},
	{TopicTender, "TenderSubmissionResponseReceived", "tender.submission.response_received", TierCompliance7y},
	{TopicTender, "TenderDecisionRecorded", "tender.decision.recorded", TierCompliance7y},
	{TopicTender, "TenderGapAccepted", "tender.gap.accepted", TierCompliance7y},
	{TopicTender, "TenderSubmitted", "tender.submitted", TierCompliance7y},
	{TopicTender, "TenderContracted", "tender.contracted", TierCompliance7y},
	{TopicTender, "TenderPurged", "tender.purged", TierCompliance7y},
	{TopicTender, "TenderDocumentPurged", "tender.document.purged", TierCompliance7y},
	{TopicTender, "TenderDeliverableAbandoned", "tender.deliverable.abandoned", TierSecurity3y},
	{TopicTender, "TenderReceived", "tender.received", TierSecurity3y},
	{TopicTender, "TenderAccepted", "tender.accepted", TierSecurity3y},
	{TopicTender, "TenderClassified", "tender.classified", TierSecurity3y},
	{TopicTender, "TenderActivated", "tender.activated", TierSecurity3y},
	{TopicTender, "TenderHeld", "tender.held", TierSecurity3y},
	{TopicTender, "TenderResumed", "tender.resumed", TierSecurity3y},
	{TopicTender, "TenderRevisionStarted", "tender.revision.started", TierSecurity3y},
	{TopicTender, "TenderRejected", "tender.rejected", TierSecurity3y},
	{TopicTender, "TenderDeclined", "tender.declined", TierSecurity3y},
	{TopicTender, "TenderWon", "tender.won", TierSecurity3y},
	{TopicTender, "TenderLost", "tender.lost", TierSecurity3y},
	{TopicTender, "TenderLapsed", "tender.lapsed", TierSecurity3y},
	{TopicTender, "TenderWithdrawn", "tender.withdrawn", TierSecurity3y},
	{TopicTender, "TenderDepartmentsChanged", "tender.departments.changed", TierSecurity3y},
	{TopicTender, "TenderDeadlineMoved", "tender.deadline.moved", TierSecurity3y},
	{TopicTender, "TenderDocumentVersionReceived", "tender.document.version_received", TierSecurity3y},
	{TopicTender, "TenderDocumentClassified", "tender.document.classified", TierSecurity3y},
	{TopicTender, "TenderDocumentRoleCorrected", "tender.document.role_corrected", TierSecurity3y},
	{TopicTender, "TenderDocumentDeleted", "tender.document.deleted", TierSecurity3y},
	{TopicTender, "TenderDocumentRestored", "tender.document.restored", TierSecurity3y},
	{TopicTender, "TenderDocumentQuarantined", "tender.document.quarantined", TierSecurity3y},
	{TopicTender, "TenderAddendumReceived", "tender.addendum.received", TierSecurity3y},
	{TopicTender, "TenderSectionSubmitted", "tender.section.submitted", TierSecurity3y},
	{TopicTender, "TenderSectionReviewed", "tender.section.reviewed", TierSecurity3y},
	{TopicTender, "TenderSectionReturned", "tender.section.returned", TierSecurity3y},
	{TopicTender, "TenderGapRaised", "tender.gap.raised", TierSecurity3y},
	{TopicTender, "TenderGapResolved", "tender.gap.resolved", TierSecurity3y},
	{TopicTender, "TenderClarificationIssued", "tender.clarification.issued", TierSecurity3y},
	{TopicTender, "TenderClarificationAnswered", "tender.clarification.answered", TierSecurity3y},
	{TopicTender, "TenderRecommendationReady", "tender.recommendation.ready", TierAccess90d},
	{TopicTender, "TenderGrantRequired", "tender.grant.required", TierAccess90d},
	{TopicTender, "TenderStageStartFailed", "tender.stage.start_failed", TierAccess90d},
	{TopicTender, "TenderStageTriggerMet", "tender.stage.trigger_met", TierAccess90d},
	{TopicTender, "TenderDocumentIndexed", "tender.document.indexed", TierAccess90d},
	{TopicTender, "TenderKeyInformationExtracted", "tender.key_information.extracted", TierAccess90d},
	{TopicTender, "TenderKeyInformationReExtracted", "tender.key_information.re_extracted", TierAccess90d},
	{TopicTender, "TenderDeadlineApproaching", "tender.deadline.approaching", TierAccess90d},
	// IAM-D (Tender departure-lifecycle, LLD rev 0.43)
	{TopicTender, "TenderTenantKeyDestroyed", "tender.tenant_key.destroyed", TierCompliance7y},
	{TopicTender, "TenderTenantExportDownloaded", "tender.tenant_export.downloaded", TierCompliance7y},
	{TopicTender, "TenderTenantExportReady", "tender.tenant_export.ready", TierCompliance7y},
	{TopicTender, "TenderErasureApplied", "tender.erasure.applied", TierCompliance7y},
	// B3 (§16.8, LLD rev 0.49)
	{TopicTender, "TenderErasureRequested", "tender.erasure.requested", TierCompliance7y},
	{TopicTender, "TenderOutcomeRecorded", "tender.outcome.recorded", TierSecurity3y},
	{TopicTender, "TenderDetailsChanged", "tender.details_changed", TierSecurity3y},
	{TopicTender, "TenderDeliverableChanged", "tender.deliverable.changed", TierAccess90d},
	{TopicTender, "TenderSectionSourceRemoved", "tender.section.source_removed", TierAccess90d},
	{TopicBilling, "TenantPlanChanged", "tenant.plan_changed", TierSecurity3y},
	{TopicBilling, "TenantPaymentPastDue", "tenant.payment_past_due", TierSecurity3y},
	{TopicBilling, "TenantSubscriptionCancelled", "tenant.subscription_cancelled", TierSecurity3y},
	{TopicBilling, "TenantReactivated", "tenant.reactivated", TierSecurity3y},
	{TopicBilling, "TenantSeatsChanged", "tenant.seats_changed", TierSecurity3y},
	{TopicBilling, "TenantQuotaAddOnChanged", "billing.token_addon.purchased", TierSecurity3y},
	{TopicUsage, "TenantQuotaWarning", "usage.quota.warning", TierAccess90d},
	{TopicUsage, "TenantQuotaExceeded", "usage.quota.exceeded", TierAccess90d},
	{TopicUsage, "TenantQuotaRestored", "usage.quota.restored", TierAccess90d},
	{TopicEntitlement, "tenant_entitlements_changed", "entitlement.tenant_changed", TierSecurity3y},
	{TopicWFWorkflow, "TaskCreated", "workflow.task.created", TierAccess90d},
	{TopicWFWorkflow, "TaskSLAWarning", "workflow.task.sla_warning", TierAccess90d},
	{TopicWFWorkflow, "TaskSLABreached", "workflow.task.sla_breached", TierAccess90d},
	{TopicWFWorkflow, "TaskDeferred", "workflow.task.deferred", TierAccess90d},
	{TopicWFWorkflow, "TaskReassigned", "workflow.task.reassigned", TierSecurity3y},
	{TopicWFWorkflow, "WorkflowFinished", "workflow.finished", TierAccess90d},
	{TopicWFTemplate, "TemplatePublished", "workflow.template.published", TierSecurity3y},
	// llm-generation-events / llm-index-events (D-33, LLD rev 0.44)
	{TopicLLMGeneration, "GenerationCompleted", "llm.generation.completed", TierCompliance7y},
	{TopicLLMGeneration, "SectionRegenerated", "llm.section.regenerated", TierCompliance7y},
	{TopicLLMGeneration, "FactConflictResolved", "llm.fact_conflict.resolved", TierCompliance7y},
	{TopicLLMGeneration, "ArtefactPurged", "llm.artefact.purged", TierCompliance7y},
	{TopicLLMGeneration, "GenerationFailed", "llm.generation.failed", TierAccess90d},
	{TopicLLMGeneration, "GenerationCancelled", "llm.generation.cancelled", TierAccess90d},
	{TopicLLMIndex, "ArtefactArchived", "llm.artefact.archived", TierSecurity3y},
	{TopicLLMIndex, "SectionFlagged", "llm.section.flagged", TierSecurity3y},
}

// lldDirectWrite is §7.1's direct-write rows (the only AL-5/AL-6 types, D-6).
var lldDirectWrite = map[string]RetentionTier{
	"config.tenant_setting.changed":                 TierSecurity3y,
	"config.idp.changed":                            TierSecurity3y,
	"tenant.owner_signed_up":                        TierSecurity3y,
	"security.cross_tenant_access":                  TierCompliance7y,
	"config.department.created":                     TierSecurity3y,
	"config.department.updated":                     TierSecurity3y,
	"config.plan.updated":                           TierSecurity3y,
	"config.plan.trial_profile.updated":             TierSecurity3y,
	"config.group_mapping.department_roles.changed": TierSecurity3y,
	"config.group_mapping.departments.changed":      TierSecurity3y,
	"config.group_mapping.tenant_roles.changed":     TierSecurity3y,
	"config.tender_acl.granted":                     TierSecurity3y,
	"config.tender_acl.revoked":                     TierSecurity3y,
	"config.tender_acl.cascade":                     TierSecurity3y,
	"invitation.created":                            TierSecurity3y,
	"invitation.revoked":                            TierSecurity3y,
	"invitation.expired":                            TierSecurity3y,
	"config.entitlement_override.set":               TierSecurity3y,
	"config.entitlement_override.removed":           TierSecurity3y,
	"config.entitlement_override.expired":           TierSecurity3y,
	"config.trial_assignment.set":                   TierSecurity3y,
	"billing.adjustment.issued":                     TierSecurity3y,
	"billing.refund.issued":                         TierSecurity3y,
	"billing.token_addon.granted":                   TierSecurity3y,
	"billing.token_addon.adjusted":                  TierSecurity3y,
	"billing.token_addon.revoked":                   TierSecurity3y,
	"billing.token_addon.expired":                   TierSecurity3y,
	"billing.token_addon.expiry_deferred":           TierSecurity3y,
	"billing.token_addon.shortfall_resolved":        TierSecurity3y,
	"commercial.cross_tenant_job.ran":               TierSecurity3y,
	"commercial.usage.corrected":                    TierSecurity3y,
	"legal.terms.accepted":                          TierCompliance7y,
	"billing.conversion.stub":                       TierSecurity3y,
	"billing.conversion.reverted":                   TierSecurity3y,
	"billing.saga.resolved":                         TierSecurity3y,
	"billing.collection.paused":                     TierSecurity3y,
	"billing.invoice.suspension_disposition":        TierSecurity3y,
	"billing.price_book.changed":                    TierSecurity3y,
	"billing.provider.certified":                    TierSecurity3y,
	"billing.provider.certification_revoked":        TierSecurity3y,
	"billing.provider.certification_reviewed":       TierSecurity3y,
	"billing.trial_addon_cap.changed":               TierSecurity3y,
	"config.audit_delivery.requeued":                TierCompliance7y,
	"config.audit_delivery.discarded":               TierCompliance7y,
	"config.audit_delivery.resolved":                TierCompliance7y,
	"config.audit_delivery.purged":                  TierCompliance7y,
	"config.group_mapping.purged":                   TierSecurity3y,
	"email.suppression_removed":                     TierSecurity3y,
	"config.integration.slack.installed":            TierCompliance7y,
	"config.integration.slack.uninstalled":          TierCompliance7y,
	"config.integration.teams.installed":            TierCompliance7y,
	"config.integration.teams.uninstalled":          TierCompliance7y,
	// Company Records Service (rev 0.54, D-35)
	"company_records.trade.created":           TierSecurity3y,
	"company_records.trade.renamed":           TierSecurity3y,
	"company_records.trade.retired":           TierSecurity3y,
	"company_records.trade.returned":          TierSecurity3y,
	"company_records.client.created":          TierSecurity3y,
	"company_records.client.updated":          TierSecurity3y,
	"company_records.client.archived":         TierSecurity3y,
	"company_records.client.restored":         TierSecurity3y,
	"company_records.client.contact_erased":   TierCompliance7y,
	"company_records.vendor.created":          TierSecurity3y,
	"company_records.vendor.updated":          TierSecurity3y,
	"company_records.vendor.archived":         TierSecurity3y,
	"company_records.vendor.restored":         TierSecurity3y,
	"company_records.vendor.contact_erased":   TierCompliance7y,
	"company_records.library.versioned":       TierSecurity3y,
	"company_records.library.retired":         TierSecurity3y,
	"company_records.library.returned":        TierSecurity3y,
	"company_records.library.promoted":        TierSecurity3y,
	"company_records.privacy.contact_erasure": TierCompliance7y,
	"company_records.privacy.contact_access":  TierSecurity3y,
	"company_records.tenant.records_deleted":  TierCompliance7y,
}

func TestTaxonomy_EveryLLDBusRowMaps_ALD3(t *testing.T) {
	for _, row := range lldTable {
		et, tier, known := ClassifyBus(row.topic, row.sourceType)
		if !known || et != row.entryType || tier != row.tier {
			t.Errorf("%s/%s → (%s,%s,%v), want (%s,%s)", row.topic, row.sourceType, et, tier, known, row.entryType, row.tier)
		}
	}
	if got := len(BusMappings()); got != len(lldTable)+busAliasCount {
		t.Errorf("code has %d bus rows, LLD §7.1 has %d (+%d D-7 aliases)", got, len(lldTable), busAliasCount)
	}
}

func TestTaxonomy_DirectWriteRowsExact_D6(t *testing.T) {
	n := 0
	for et, tier := range EntryTypes() {
		if IsDirectWriteEntryType(et) {
			n++
			if lldDirectWrite[et] != tier {
				t.Errorf("%s: tier %s, want %s", et, tier, lldDirectWrite[et])
			}
		}
	}
	if n != len(lldDirectWrite) {
		t.Errorf("%d direct-write types in code, %d in LLD §7.1", n, len(lldDirectWrite))
	}
	for _, row := range lldTable {
		if IsDirectWriteEntryType(row.entryType) {
			t.Errorf("bus type %s must not be accepted via direct-write (D-6)", row.entryType)
		}
	}
}

// §25 frozen vocabulary: every entry_type matches the CI shape, is reached by
// a bus row or is a direct-write row, and has a tier.
func TestTaxonomy_VocabularyShapeAndCoverage(t *testing.T) {
	reached := map[string]bool{}
	for _, et := range PayloadRefinedEntryTypes() {
		reached[et] = true
	}
	for _, m := range BusMappings() {
		reached[m.EntryType] = true
		if _, ok := TierFor(m.EntryType); !ok {
			t.Errorf("bus row points at unknown entry_type %s", m.EntryType)
		}
	}
	for et, tier := range EntryTypes() {
		if !ValidEntryTypeShape(et) {
			t.Errorf("%s fails the vocabulary shape", et)
		}
		if tier != TierCompliance7y && tier != TierSecurity3y && tier != TierAccess90d {
			t.Errorf("%s has invalid tier %q", et, tier)
		}
		if !reached[et] && !IsDirectWriteEntryType(et) {
			t.Errorf("%s is neither reachable from a topic nor direct-write", et)
		}
	}
	if len(EntryTypes()) != 200 {
		t.Errorf("vocabulary size %d; LLD §25 lists 200 (excluding <domain>.unknown)", len(EntryTypes()))
	}
}

// AL-EVT-4 / AL-D9: an unrecognized type is classified <domain>.unknown at
// security_3y — persisted and alarmed, never dropped.
func TestTaxonomy_UnknownTypeFailSafe_ALEVT4(t *testing.T) {
	cases := map[string]string{
		TopicAuth: "auth.unknown", TopicMembership: "membership.unknown", TopicBilling: "billing.unknown",
		TopicWFWorkflow: "workflow.unknown", TopicWFTemplate: "workflow.unknown", "some.new.topic": "unmapped.unknown",
	}
	for topic, want := range cases {
		et, tier, known := ClassifyBus(topic, "BrandNewEvent")
		if known || et != want || tier != TierSecurity3y {
			t.Errorf("%s → (%s,%s,%v), want (%s,security_3y,false)", topic, et, tier, known, want)
		}
		if !ValidEntryTypeShape(et) {
			t.Errorf("%s fails the vocabulary shape", et)
		}
	}
	if _, ok := TierFor("auth.unknown"); ok {
		t.Error("<domain>.unknown must not be a taxonomy value (not direct-writable)")
	}
}

// Decision D-7: Workflow Engine's dotted wire types map to the LLD entries;
// other workflow wire types stay on the fail-safe path.
func TestTaxonomy_WorkflowWireAliases_D7(t *testing.T) {
	for wire, want := range map[string]string{
		"workflow.task.created": "workflow.task.created", "workflow.task.sla-warning": "workflow.task.sla_warning",
		"workflow.task.sla-breached": "workflow.task.sla_breached", "workflow.task.deferred": "workflow.task.deferred",
		"workflow.task.reassigned": "workflow.task.reassigned", "workflow.instance.finished": "workflow.finished",
	} {
		if et, _, ok := ClassifyBus(TopicWFWorkflow, wire); !ok || et != want {
			t.Errorf("%s → %s/%v, want %s", wire, et, ok, want)
		}
	}
	if et, _, ok := ClassifyBus(TopicWFTemplate, "workflow.template.published"); !ok || et != "workflow.template.published" {
		t.Errorf("template alias → %s/%v", et, ok)
	}
	if et, _, ok := ClassifyBus(TopicWFWorkflow, "workflow.task.claimed"); ok || et != "workflow.unknown" {
		t.Errorf("unmapped wire type → %s/%v", et, ok)
	}
}

// EventTypeLabel keeps only types the §7.1 taxonomy knows for the topic, so a
// producer can never create unbounded metric label cardinality.
func TestEventTypeLabel(t *testing.T) {
	for _, tc := range []struct{ topic, typ, want string }{
		{TopicUser, "UserDeleted", "UserDeleted"},
		{TopicUser, "TenantOffboarded", "unknown"}, // real type, wrong topic
		{TopicUser, "NoSuchEvent", "unknown"},
		{TopicUser, "", "unknown"},
		{"no.such.topic", "UserDeleted", "unknown"},
	} {
		if got := EventTypeLabel(tc.topic, tc.typ); got != tc.want {
			t.Errorf("EventTypeLabel(%q, %q) = %q, want %q", tc.topic, tc.typ, got, tc.want)
		}
	}
}

// rev 0.31: legal.terms.accepted is a compliance_7y direct-write type that
// only the listed producers may write; every other direct-write type keeps
// the D-6 default (any mesh-admitted caller).
func TestTaxonomy_TermsAcceptedProducerRestricted(t *testing.T) {
	const et = "legal.terms.accepted"
	if tier, ok := TierFor(et); !ok || tier != TierCompliance7y || !IsDirectWriteEntryType(et) {
		t.Fatalf("%s: tier=%s known=%v direct=%v", et, tier, ok, IsDirectWriteEntryType(et))
	}
	if got := DirectWriteProducers(et); len(got) != 1 || got[0] != "iam-realm-provisioner" {
		t.Errorf("producers = %v, want [iam-realm-provisioner]", got)
	}
	if !DirectWriteProducerAllowed(et, "iam-realm-provisioner") {
		t.Error("iam-realm-provisioner must be allowed")
	}
	for _, src := range []string{"iam-org-membership", "iam-catalog-admin", "", "IAM-REALM-PROVISIONER"} {
		if DirectWriteProducerAllowed(et, src) {
			t.Errorf("%q must not be allowed to write %s", src, et)
		}
	}
	// The returned slice is a copy: mutating it does not widen the list.
	DirectWriteProducers(et)[0] = "iam-org-membership"
	if DirectWriteProducerAllowed(et, "iam-org-membership") {
		t.Error("DirectWriteProducers must return a copy")
	}
	restricted := map[string]bool{
		et:                                     true,
		"config.group_mapping.purged":          true,
		"email.suppression_removed":            true,
		"config.integration.slack.installed":   true,
		"config.integration.slack.uninstalled": true,
		"config.integration.teams.installed":   true,
		"config.integration.teams.uninstalled": true,
		// Company Records Service (rev 0.54, D-35): all 21 types are producer-restricted to company-records.
		"company_records.trade.created":           true,
		"company_records.trade.renamed":           true,
		"company_records.trade.retired":           true,
		"company_records.trade.returned":          true,
		"company_records.client.created":          true,
		"company_records.client.updated":          true,
		"company_records.client.archived":         true,
		"company_records.client.restored":         true,
		"company_records.client.contact_erased":   true,
		"company_records.vendor.created":          true,
		"company_records.vendor.updated":          true,
		"company_records.vendor.archived":         true,
		"company_records.vendor.restored":         true,
		"company_records.vendor.contact_erased":   true,
		"company_records.library.versioned":       true,
		"company_records.library.retired":         true,
		"company_records.library.returned":        true,
		"company_records.library.promoted":        true,
		"company_records.privacy.contact_erasure": true,
		"company_records.privacy.contact_access":  true,
		"company_records.tenant.records_deleted":  true,
	}
	for e := range EntryTypes() {
		if !restricted[e] && DirectWriteProducers(e) != nil {
			t.Errorf("%s unexpectedly producer-restricted", e)
		}
		if !restricted[e] && !DirectWriteProducerAllowed(e, "anything") {
			t.Errorf("%s must keep the D-6 default", e)
		}
	}
}

// rev 0.34 (PA-OQ-19): config.group_mapping.purged is a security_3y
// direct-write type only Group Mapping may write.
func TestTaxonomy_GroupMappingPurgedProducerRestricted(t *testing.T) {
	const et = "config.group_mapping.purged"
	if tier, ok := TierFor(et); !ok || tier != TierSecurity3y || !IsDirectWriteEntryType(et) {
		t.Fatalf("%s: tier=%s known=%v direct=%v", et, tier, ok, IsDirectWriteEntryType(et))
	}
	if got := DirectWriteProducers(et); len(got) != 1 || got[0] != "iam-group-mapping" {
		t.Errorf("producers = %v, want [iam-group-mapping]", got)
	}
	if !DirectWriteProducerAllowed(et, "iam-group-mapping") {
		t.Error("iam-group-mapping must be allowed")
	}
	for _, src := range []string{"iam-org-membership", "group-mapping", "", "iam-realm-provisioner"} {
		if DirectWriteProducerAllowed(et, src) {
			t.Errorf("%q must not be allowed to write %s", src, et)
		}
	}
}

// rev 0.52 (NA-OQ-3): email.suppression_removed is a security_3y direct-write
// type only notification-api may write.
func TestTaxonomy_SuppressionRemovedProducerRestricted(t *testing.T) {
	const et = "email.suppression_removed"
	if tier, ok := TierFor(et); !ok || tier != TierSecurity3y || !IsDirectWriteEntryType(et) {
		t.Fatalf("%s: tier=%s known=%v direct=%v", et, tier, ok, IsDirectWriteEntryType(et))
	}
	if got := DirectWriteProducers(et); len(got) != 1 || got[0] != "notification-api" {
		t.Errorf("producers = %v, want [notification-api]", got)
	}
	if !DirectWriteProducerAllowed(et, "notification-api") {
		t.Error("notification-api must be allowed")
	}
	for _, src := range []string{"iam-org-membership", "notification-system", "", "NOTIFICATION-API"} {
		if DirectWriteProducerAllowed(et, src) {
			t.Errorf("%q must not be allowed to write %s", src, et)
		}
	}
}

// BL-OQ-23: Billing's TenantQuotaAddOnChanged is classified by data.reason.
func TestTaxonomy_TokenAddOnReasonRefinement(t *testing.T) {
	cases := map[string]struct {
		payload map[string]any
		want    string
	}{
		"purchase":       {map[string]any{"reason": "purchase"}, "billing.token_addon.purchased"},
		"refund":         {map[string]any{"reason": "refund"}, "billing.token_addon.refunded"},
		"missing_reason": {map[string]any{}, "billing.token_addon.purchased"},
		"new_reason":     {map[string]any{"reason": "something_new"}, "billing.token_addon.purchased"},
		"nil_payload":    {nil, "billing.token_addon.purchased"},
	}
	for name, c := range cases {
		et, tier, known := ClassifyBusPayload(TopicBilling, "TenantQuotaAddOnChanged", c.payload)
		if !known || et != c.want || tier != TierSecurity3y {
			t.Errorf("%s → (%s,%s,%v), want (%s,security_3y,true)", name, et, tier, known, c.want)
		}
	}
	// Only Billing's event is refined: the same field on another type is ignored.
	if et, _, _ := ClassifyBusPayload(TopicBilling, "TenantPlanChanged", map[string]any{"reason": "refund"}); et != "tenant.plan_changed" {
		t.Errorf("TenantPlanChanged refined to %s", et)
	}
	if IsDirectWriteEntryType("billing.token_addon.refunded") {
		t.Error("billing.token_addon.refunded is bus-sourced, not direct-write (D-6)")
	}
}
