package domain

import "regexp"

// RetentionTier is how long a row is stored (LLD §4.1, §15.2). Assigned once
// at write time from the entry_type → tier map and never shortened
// (AL-INV-6). Durations are compiled constants, never configuration (§12).
type RetentionTier string

// RetentionTier values — the audit_retention_tier enum.
const (
	TierCompliance7y RetentionTier = "compliance_7y"
	TierSecurity3y   RetentionTier = "security_3y"
	TierAccess90d    RetentionTier = "access_90d"
)

// Consumed topics (logical names, LLD §7.1 / §25).
const (
	TopicAuth           = "iam.auth.events"
	TopicUser           = "iam.user.events"
	TopicMembership     = "iam.membership.events"
	TopicTenant         = "iam.tenant.events"
	TopicDelegation     = "iam.delegation.events"
	TopicServiceAccount = "iam.serviceaccount.events"
	TopicTender         = "tender.events"
	TopicBilling        = "billing.events"
	TopicUsage          = "usage.events"
	TopicEntitlement    = "entitlement.events" // Commercial domain Entitlements service (CD-21)
	TopicWFWorkflow     = "wf.workflow.events"
	TopicWFTemplate     = "wf.template.events"
	TopicLLMGeneration  = "llm-generation-events" // AI team confirmed 2026-12-01; D-34
	TopicLLMIndex       = "llm-index-events"      // AI team confirmed 2026-12-01; D-34
)

// entryTypeShape is the CI-asserted vocabulary shape (LLD §4.1).
var entryTypeShape = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ValidEntryTypeShape reports whether s matches <domain>.<object>[.<action>].
func ValidEntryTypeShape(s string) bool { return entryTypeShape.MatchString(s) }

// taxonomyEntry is one entry_type and how it may arrive.
type taxonomyEntry struct {
	tier RetentionTier
	// directWrite marks the non-bus "direct audit write" rows of §7.1 — the
	// only entry types AL-5/AL-6 accept (decision D-6).
	directWrite bool
	// producers, when non-empty, is the closed set of source_service values
	// AL-5/AL-6 accept this direct-write type from (rev 0.31). Empty means
	// any mesh-admitted caller, the D-6 default. It narrows the mesh
	// allow-list (deploy/helm internalCallers), never widens it.
	producers []string
}

// termsAcceptedProducers may write legal.terms.accepted (LLD §7.1, rev
// 0.31): Realm Provisioner records the tenant owner's acceptance at signup
// (RP-1/RP-2). A future re-acceptance flow (a later terms version accepted
// in-product) is added by appending its service here, e.g.
// "iam-org-membership" — plus its pod/SPIFFE id in the Helm internal-caller
// lists if it is not already there — and a §7.1 note; no schema change.
var termsAcceptedProducers = []string{"iam-realm-provisioner"}

// groupMappingPurgedProducers may write config.group_mapping.purged (LLD
// §7.1, rev 0.34, PA-OQ-19): only Group Mapping deletes a tenant's mappings
// on TenantMembershipsPurged, so no other service may claim to have done it.
var groupMappingPurgedProducers = []string{"iam-group-mapping"}

// suppressionRemovedProducers may write email.suppression_removed (LLD §7.1,
// rev 0.52, NA-OQ-3): only notification-api drives the O-3 DELETE path, so
// no other service may claim to have removed an email suppression.
var suppressionRemovedProducers = []string{"notification-api"}

// integrationProducers may write config.integration.* entry types (LLD §7.1,
// rev 0.53, NA-OQ-4): only notification-api manages third-party integration
// lifecycle (Slack, Teams install/uninstall).
var integrationProducers = []string{"notification-api"}

// companyRecordsProducers may write company_records.* entry types (LLD §7.1,
// rev 0.54, Tender team 2026-12-17): only company-records manages the Company
// Records domain, so no other service may claim to have produced these entries.
var companyRecordsProducers = []string{"company-records"}

// entryTypes is the frozen §7.1 / §25 vocabulary (AL-D2 tier rule:
// approval/auth-failure/credential/privilege → 7 y; configuration/
// lifecycle/delegation/invitations/profile/workflow-assignment → 3 y;
// successful access/operational → 90 d).
var entryTypes = map[string]taxonomyEntry{
	// iam.auth.events
	"auth.login.success":  {tier: TierAccess90d},
	"auth.login.failure":  {tier: TierCompliance7y},
	"auth.password.reset": {tier: TierCompliance7y},
	"auth.mfa.enrolled":   {tier: TierCompliance7y},
	"auth.mfa.reset":      {tier: TierCompliance7y},
	"auth.email.verified": {tier: TierAccess90d},
	// iam.user.events
	"user.provisioned":          {tier: TierSecurity3y},
	"user.updated":              {tier: TierSecurity3y},
	"user.status.changed":       {tier: TierSecurity3y},
	"user.availability.changed": {tier: TierAccess90d},
	"user.deleted":              {tier: TierSecurity3y},
	// iam.membership.events
	"membership.department.granted":       {tier: TierCompliance7y},
	"membership.department.revoked":       {tier: TierCompliance7y},
	"membership.department.level_changed": {tier: TierCompliance7y},
	"membership.role.granted":             {tier: TierCompliance7y},
	"membership.role.revoked":             {tier: TierCompliance7y},
	"membership.revoked":                  {tier: TierCompliance7y},
	"membership.purged":                   {tier: TierCompliance7y},
	"tender.assignee.overridden":          {tier: TierCompliance7y},
	"tenant.state.changed":                {tier: TierSecurity3y},
	"tenant.seat_overage.started":         {tier: TierSecurity3y},
	"tenant.seat_overage.resolved":        {tier: TierSecurity3y},
	// iam.tenant.events
	"tenant.created":              {tier: TierSecurity3y},
	"tenant.trial_started":        {tier: TierSecurity3y},
	"tenant.identity_provisioned": {tier: TierSecurity3y},
	"tenant.realm_ready":          {tier: TierSecurity3y},
	"tenant.converted":            {tier: TierSecurity3y},
	"tenant.direct_paid_signup":   {tier: TierSecurity3y},
	"tenant.trial_expired":        {tier: TierSecurity3y},
	"tenant.trial_reactivated":    {tier: TierSecurity3y},
	"tenant.suspended":            {tier: TierSecurity3y},
	"tenant.offboarded":           {tier: TierSecurity3y},
	"tenant.reactivated":          {tier: TierSecurity3y},
	// iam.delegation.events
	"delegation.started":              {tier: TierSecurity3y},
	"delegation.ended":                {tier: TierSecurity3y},
	"delegation.review_requested":     {tier: TierSecurity3y},
	"delegation.escalation_requested": {tier: TierSecurity3y},
	// iam.serviceaccount.events
	"serviceaccount.registered":         {tier: TierCompliance7y},
	"serviceaccount.credential.issued":  {tier: TierCompliance7y},
	"serviceaccount.credential.rotated": {tier: TierCompliance7y},
	"serviceaccount.credential.revoked": {tier: TierCompliance7y},
	"serviceaccount.revoked":            {tier: TierCompliance7y},
	// tender.events
	"tender.section.approved": {tier: TierCompliance7y},
	"tender.access.granted":   {tier: TierCompliance7y},
	"tender.restricted":       {tier: TierCompliance7y},
	// TND-Q7 (Tender HLD v0.14 §13.5; LLD rev 0.40): tiers confirmed by Audit Log, names agreed with Tender
	"tender.access.revoked":               {tier: TierCompliance7y},
	"tender.deliverable.approved":         {tier: TierCompliance7y},
	"tender.submission.issued":            {tier: TierCompliance7y},
	"tender.submission.response_received": {tier: TierCompliance7y},
	"tender.decision.recorded":            {tier: TierCompliance7y},
	"tender.gap.accepted":                 {tier: TierCompliance7y},
	"tender.submitted":                    {tier: TierCompliance7y},
	"tender.contracted":                   {tier: TierCompliance7y},
	"tender.purged":                       {tier: TierCompliance7y},
	"tender.document.purged":              {tier: TierCompliance7y},
	// IAM-D (Tender, 2026-12-01; LLD rev 0.43): departed-tenant key destruction, export download and erasure records
	"tender.tenant_key.destroyed":         {tier: TierCompliance7y},
	"tender.tenant_export.downloaded":     {tier: TierCompliance7y},
	"tender.tenant_export.ready":          {tier: TierCompliance7y},
	"tender.erasure.applied":              {tier: TierCompliance7y},
	"tender.erasure.requested":            {tier: TierCompliance7y}, // B3 (§16.8, rev 0.51): formal erasure request; 7y so the request itself survives the subject's deletion
	"tender.deliverable.abandoned":        {tier: TierSecurity3y},
	"tender.received":                     {tier: TierSecurity3y},
	"tender.accepted":                     {tier: TierSecurity3y},
	"tender.classified":                   {tier: TierSecurity3y},
	"tender.activated":                    {tier: TierSecurity3y},
	"tender.held":                         {tier: TierSecurity3y},
	"tender.resumed":                      {tier: TierSecurity3y},
	"tender.revision.started":             {tier: TierSecurity3y},
	"tender.rejected":                     {tier: TierSecurity3y},
	"tender.declined":                     {tier: TierSecurity3y},
	"tender.won":                          {tier: TierSecurity3y},
	"tender.lost":                         {tier: TierSecurity3y},
	"tender.lapsed":                       {tier: TierSecurity3y},
	"tender.withdrawn":                    {tier: TierSecurity3y},
	"tender.departments.changed":          {tier: TierSecurity3y},
	"tender.deadline.moved":               {tier: TierSecurity3y},
	"tender.document.version_received":    {tier: TierSecurity3y},
	"tender.document.classified":          {tier: TierSecurity3y},
	"tender.document.role_corrected":      {tier: TierSecurity3y},
	"tender.document.deleted":             {tier: TierSecurity3y},
	"tender.document.restored":            {tier: TierSecurity3y},
	"tender.document.quarantined":         {tier: TierSecurity3y},
	"tender.addendum.received":            {tier: TierSecurity3y},
	"tender.section.submitted":            {tier: TierSecurity3y},
	"tender.section.reviewed":             {tier: TierSecurity3y},
	"tender.section.returned":             {tier: TierSecurity3y},
	"tender.gap.raised":                   {tier: TierSecurity3y},
	"tender.gap.resolved":                 {tier: TierSecurity3y},
	"tender.clarification.issued":         {tier: TierSecurity3y},
	"tender.clarification.answered":       {tier: TierSecurity3y},
	"tender.outcome.recorded":             {tier: TierSecurity3y}, // B3 (§16.8, rev 0.51): final tender outcome formally recorded
	"tender.details_changed":              {tier: TierSecurity3y}, // B3 (§16.8, rev 0.51): core metadata change (title, value, deadlines)
	"tender.recommendation.ready":         {tier: TierAccess90d},
	"tender.grant.required":               {tier: TierAccess90d},
	"tender.stage.start_failed":           {tier: TierAccess90d},
	"tender.stage.trigger_met":            {tier: TierAccess90d},
	"tender.document.indexed":             {tier: TierAccess90d},
	"tender.key_information.extracted":    {tier: TierAccess90d},
	"tender.key_information.re_extracted": {tier: TierAccess90d},
	"tender.deadline.approaching":         {tier: TierAccess90d},
	"tender.deliverable.changed":          {tier: TierAccess90d}, // B3 (§16.8, rev 0.51): deliverable content or deadline edited
	"tender.section.source_removed":       {tier: TierAccess90d}, // B3 (§16.8, rev 0.51): source document detached from a section
	// billing.events (tenant.reactivated is shared with iam.tenant.events)
	"tenant.plan_changed":           {tier: TierSecurity3y},
	"tenant.payment_past_due":       {tier: TierSecurity3y},
	"tenant.subscription_cancelled": {tier: TierSecurity3y},
	"tenant.seats_changed":          {tier: TierSecurity3y}, // CD-21: Billing TenantSeatsChanged (Commercial HLD §9.1)
	"billing.token_addon.purchased": {tier: TierSecurity3y}, // IAM-7: Billing TenantQuotaAddOnChanged (CD-55; Commercial HLD §8.6.2/§9.4)
	"billing.token_addon.refunded":  {tier: TierSecurity3y}, // Billing BL-OQ-23: TenantQuotaAddOnChanged with reason "refund" (payload refinement, ClassifyBusPayload)
	// usage.events
	"usage.quota.warning":  {tier: TierAccess90d},
	"usage.quota.exceeded": {tier: TierAccess90d},
	"usage.quota.restored": {tier: TierAccess90d}, // CD-21: new v0.7 event; headroom restored after exhaustion
	// entitlement.events (CD-21: Commercial domain Entitlements service)
	"entitlement.tenant_changed": {tier: TierSecurity3y},
	// llm-generation-events / llm-index-events (AI team, 2026-12-01; D-34, LLD rev 0.44)
	// compliance_7y: generation output used in legal/tender work; artifact purge = data destruction.
	// Wire types confirmed by HLD v1.60 §9.4: GenerationCompleted, GenerationFailed, GenerationCancelled.
	// SectionRegenerated, FactConflictResolved, ArtefactPurged, ArtefactArchived, SectionFlagged not yet
	// in HLD catalog — confirm with AI team before first deployment (LLD D-34).
	"llm.generation.completed":   {tier: TierCompliance7y},
	"llm.section.regenerated":    {tier: TierCompliance7y},
	"llm.fact_conflict.resolved": {tier: TierCompliance7y},
	"llm.artefact.purged":        {tier: TierCompliance7y},
	"llm.generation.failed":      {tier: TierAccess90d},
	"llm.generation.cancelled":   {tier: TierAccess90d},
	"llm.artefact.archived":      {tier: TierSecurity3y},
	"llm.section.flagged":        {tier: TierSecurity3y},
	// wf.workflow.events / wf.template.events
	"workflow.task.created":       {tier: TierAccess90d},
	"workflow.task.sla_warning":   {tier: TierAccess90d},
	"workflow.task.sla_breached":  {tier: TierAccess90d},
	"workflow.task.deferred":      {tier: TierAccess90d},
	"workflow.task.reassigned":    {tier: TierSecurity3y},
	"workflow.finished":           {tier: TierAccess90d},
	"workflow.template.published": {tier: TierSecurity3y},
	// direct-write (AL-D1; the only types AL-5/AL-6 accept — D-6)
	"config.tenant_setting.changed": {tier: TierSecurity3y, directWrite: true},
	// Notification O-3 DELETE (NA-OQ-3, rev 0.52): producer-restricted to notification-api.
	"email.suppression_removed": {tier: TierSecurity3y, directWrite: true, producers: suppressionRemovedProducers},
	// Notification integration lifecycle (NA-OQ-4, rev 0.53): third-party integrations (Slack, Teams)
	// installed or uninstalled by a tenant admin. compliance_7y — these are configuration change
	// records with legal/audit significance. Producer-restricted to notification-api.
	"config.integration.slack.installed":   {tier: TierCompliance7y, directWrite: true, producers: integrationProducers},
	"config.integration.slack.uninstalled": {tier: TierCompliance7y, directWrite: true, producers: integrationProducers},
	"config.integration.teams.installed":   {tier: TierCompliance7y, directWrite: true, producers: integrationProducers},
	"config.integration.teams.uninstalled": {tier: TierCompliance7y, directWrite: true, producers: integrationProducers},
	"config.idp.changed":                   {tier: TierSecurity3y, directWrite: true},
	"tenant.owner_signed_up":               {tier: TierSecurity3y, directWrite: true},
	"security.cross_tenant_access":         {tier: TierCompliance7y, directWrite: true},
	"config.department.created":            {tier: TierSecurity3y, directWrite: true},
	"config.department.updated":            {tier: TierSecurity3y, directWrite: true},
	// Catalog role lifecycle (ADR-0009 Option C, CAT-R1/CAT-R3, rev 0.XX).
	"config.role.created": {tier: TierSecurity3y, directWrite: true},
	"config.role.updated": {tier: TierSecurity3y, directWrite: true},
	"config.role.retired": {tier: TierSecurity3y, directWrite: true},
	"config.plan.updated": {tier: TierSecurity3y, directWrite: true},
	// Catalog CAT-5a (CD-51): a plan's trial-profile limits changed (rev 0.36).
	"config.plan.trial_profile.updated":             {tier: TierSecurity3y, directWrite: true},
	"config.group_mapping.department_roles.changed": {tier: TierSecurity3y, directWrite: true},
	"config.group_mapping.departments.changed":      {tier: TierSecurity3y, directWrite: true},
	"config.group_mapping.tenant_roles.changed":     {tier: TierSecurity3y, directWrite: true},
	// Group Mapping's tenant-purge cascade: one entry per TenantMembershipsPurged
	// (rev 0.34, PA-OQ-19). Producer-restricted.
	"config.group_mapping.purged": {tier: TierSecurity3y, directWrite: true, producers: groupMappingPurgedProducers},
	"config.tender_acl.granted":   {tier: TierSecurity3y, directWrite: true},
	"config.tender_acl.revoked":   {tier: TierSecurity3y, directWrite: true},
	"config.tender_acl.cascade":   {tier: TierSecurity3y, directWrite: true},
	"invitation.created":          {tier: TierSecurity3y, directWrite: true},
	"invitation.revoked":          {tier: TierSecurity3y, directWrite: true},
	"invitation.expired":          {tier: TierSecurity3y, directWrite: true},
	// Legal: a user's acceptance of a terms-of-service version (rev 0.31).
	// compliance_7y — kept 7 y and never redacted on erasure (AL-INV-7) —
	// and producer-restricted (termsAcceptedProducers).
	"legal.terms.accepted": {tier: TierCompliance7y, directWrite: true, producers: termsAcceptedProducers},
	// Commercial domain direct-write entries (CD-21; Entitlements and Billing operator actions)
	"config.entitlement_override.set":     {tier: TierSecurity3y, directWrite: true},
	"config.entitlement_override.removed": {tier: TierSecurity3y, directWrite: true},
	"config.entitlement_override.expired": {tier: TierSecurity3y, directWrite: true},
	"config.trial_assignment.set":         {tier: TierSecurity3y, directWrite: true}, // ENT-O3: operator sets a tenant's trial assignment (D-32)
	"billing.adjustment.issued":           {tier: TierSecurity3y, directWrite: true},
	"billing.refund.issued":               {tier: TierSecurity3y, directWrite: true},
	// Token add-on lifecycle (IAM-8/IAM-11; CD-55): purchased arrives on the bus; granted/adjusted/revoked/expired via AL-5 from Entitlements.
	"billing.token_addon.granted":            {tier: TierSecurity3y, directWrite: true},
	"billing.token_addon.adjusted":           {tier: TierSecurity3y, directWrite: true},
	"billing.token_addon.revoked":            {tier: TierSecurity3y, directWrite: true},
	"billing.token_addon.expired":            {tier: TierSecurity3y, directWrite: true}, // IAM-11: pack reaches 12 months after purchase with tokens unused
	"billing.token_addon.expiry_deferred":    {tier: TierSecurity3y, directWrite: true}, // ENT-D8: expiry deferred because Usage & Metering settlement (UM-I2) failed; once per pack per due date
	"billing.token_addon.shortfall_resolved": {tier: TierSecurity3y, directWrite: true}, // ENT-D11: disposition of an add-on shortfall (operator ENT-O7 or auto-accept ENT-I3); once per shortfall
	// Cross-tenant bulk jobs (period rollover, limit sync, reconciliation) audit one entry
	// per run, not per tenant, using the platform_tenant sentinel UUID (CD-21; HLD §7.2).
	"commercial.cross_tenant_job.ran": {tier: TierSecurity3y, directWrite: true},
	// Usage & Metering UM-O4: an operator records a metering correction for a tenant,
	// month and resource (UM-OQ-10, rev 0.42). Tenant-scoped, actor = the operator.
	"commercial.usage.corrected": {tier: TierSecurity3y, directWrite: true},
	// Billing operator actions (BL-OQ-10, rev 0.34). The price-book and
	// provider-certification types carry the platform_tenant sentinel.
	"billing.conversion.stub":                 {tier: TierSecurity3y, directWrite: true},
	"billing.conversion.reverted":             {tier: TierSecurity3y, directWrite: true},
	"billing.saga.resolved":                   {tier: TierSecurity3y, directWrite: true},
	"billing.collection.paused":               {tier: TierSecurity3y, directWrite: true},
	"billing.invoice.suspension_disposition":  {tier: TierSecurity3y, directWrite: true}, // A-9(b)/BL-OQ-25: B-O16 operator charges or voids invoices held during a suspension
	"billing.price_book.changed":              {tier: TierSecurity3y, directWrite: true},
	"billing.provider.certified":              {tier: TierSecurity3y, directWrite: true},
	"billing.provider.certification_revoked":  {tier: TierSecurity3y, directWrite: true},
	"billing.provider.certification_reviewed": {tier: TierSecurity3y, directWrite: true}, // A-10(c)/BL-OQ-26: B-O17 PCI reviewer approves or rejects a certification run
	"billing.trial_addon_cap.changed":         {tier: TierSecurity3y, directWrite: true}, // BL-OQ-31 AL-1: B-O18 operator overrides a trial tenant's token add-on cap
	// platform-audit's parked-row lifecycle: an operator re-queues, discards
	// or resolves a producer's parked audit record, and the library purges a
	// disposed row after its retention (PA-OQ-14/PA-OQ-15, rev 0.34). A
	// change to an audit record is kept 7 years like cross-tenant access;
	// any adopter may send them.
	"config.audit_delivery.requeued":  {tier: TierCompliance7y, directWrite: true},
	"config.audit_delivery.discarded": {tier: TierCompliance7y, directWrite: true},
	"config.audit_delivery.resolved":  {tier: TierCompliance7y, directWrite: true},
	"config.audit_delivery.purged":    {tier: TierCompliance7y, directWrite: true},
	// Company Records Service (Tender subsystem, ns tender-app, sa company-records; rev 0.54, D-35).
	// All direct-write, producer-restricted to company-records.
	// contact_erased / privacy.contact_erasure / tenant.records_deleted are compliance_7y so they
	// survive the subject's own redaction sweep (AL-INV-7; same logic as tender.erasure.applied).
	"company_records.trade.created":           {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.trade.renamed":           {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.trade.retired":           {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.trade.returned":          {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.client.created":          {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.client.updated":          {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.client.archived":         {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.client.restored":         {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.client.contact_erased":   {tier: TierCompliance7y, directWrite: true, producers: companyRecordsProducers},
	"company_records.vendor.created":          {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.vendor.updated":          {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.vendor.archived":         {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.vendor.restored":         {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.vendor.contact_erased":   {tier: TierCompliance7y, directWrite: true, producers: companyRecordsProducers},
	"company_records.library.versioned":       {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.library.retired":         {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.library.returned":        {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.library.promoted":        {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.privacy.contact_erasure": {tier: TierCompliance7y, directWrite: true, producers: companyRecordsProducers},
	"company_records.privacy.contact_access":  {tier: TierSecurity3y, directWrite: true, producers: companyRecordsProducers},
	"company_records.tenant.records_deleted":  {tier: TierCompliance7y, directWrite: true, producers: companyRecordsProducers},
}

type busKey struct{ topic, sourceType string }

// busTypes maps (topic, producer's verbatim type) → entry_type (§7.1). Two
// producer types are dual-source by design: MFAReset (Event Consumer and
// O&M's admin reset) and TenantReactivated (operator vs billing).
var busTypes = map[busKey]string{
	{TopicAuth, "LoginSuccess"}:  "auth.login.success",
	{TopicAuth, "LoginFailure"}:  "auth.login.failure",
	{TopicAuth, "PasswordReset"}: "auth.password.reset",
	{TopicAuth, "MFAEnrolled"}:   "auth.mfa.enrolled",
	{TopicAuth, "MFAReset"}:      "auth.mfa.reset",
	{TopicAuth, "EmailVerified"}: "auth.email.verified",

	{TopicUser, "UserProvisioned"}:         "user.provisioned",
	{TopicUser, "UserUpdated"}:             "user.updated",
	{TopicUser, "UserStatusChanged"}:       "user.status.changed",
	{TopicUser, "UserAvailabilityChanged"}: "user.availability.changed",
	{TopicUser, "UserDeleted"}:             "user.deleted",

	{TopicMembership, "DepartmentMembershipGranted"}:      "membership.department.granted",
	{TopicMembership, "DepartmentMembershipRevoked"}:      "membership.department.revoked",
	{TopicMembership, "DepartmentMembershipLevelChanged"}: "membership.department.level_changed",
	{TopicMembership, "TenantRoleGranted"}:                "membership.role.granted",
	{TopicMembership, "TenantRoleRevoked"}:                "membership.role.revoked",
	{TopicMembership, "MembershipRevoked"}:                "membership.revoked",
	{TopicMembership, "TenantMembershipsPurged"}:          "membership.purged",
	{TopicMembership, "TenderAssigneeOverridden"}:         "tender.assignee.overridden",
	{TopicMembership, "MFAReset"}:                         "auth.mfa.reset",
	{TopicMembership, "TenantStateChanged"}:               "tenant.state.changed",
	{TopicMembership, "TenantSeatOverageStarted"}:         "tenant.seat_overage.started",
	{TopicMembership, "TenantSeatOverageResolved"}:        "tenant.seat_overage.resolved",

	{TopicTenant, "TenantCreated"}:             "tenant.created",
	{TopicTenant, "TrialStarted"}:              "tenant.trial_started",
	{TopicTenant, "TenantIdentityProvisioned"}: "tenant.identity_provisioned",
	{TopicTenant, "TenantRealmReady"}:          "tenant.realm_ready",
	{TopicTenant, "TenantConverted"}:           "tenant.converted",
	{TopicTenant, "DirectPaidSignup"}:          "tenant.direct_paid_signup",
	{TopicTenant, "TrialExpired"}:              "tenant.trial_expired",
	{TopicTenant, "TrialReactivated"}:          "tenant.trial_reactivated",
	{TopicTenant, "TenantSuspended"}:           "tenant.suspended",
	{TopicTenant, "TenantOffboarded"}:          "tenant.offboarded",
	{TopicTenant, "TenantReactivated"}:         "tenant.reactivated",

	{TopicDelegation, "DelegationStarted"}:             "delegation.started",
	{TopicDelegation, "DelegationEnded"}:               "delegation.ended",
	{TopicDelegation, "DelegationReviewRequested"}:     "delegation.review_requested",
	{TopicDelegation, "DelegationEscalationRequested"}: "delegation.escalation_requested",

	{TopicServiceAccount, "ServiceAccountRegistered"}:        "serviceaccount.registered",
	{TopicServiceAccount, "ServiceAccountCredentialIssued"}:  "serviceaccount.credential.issued",
	{TopicServiceAccount, "ServiceAccountCredentialRotated"}: "serviceaccount.credential.rotated",
	{TopicServiceAccount, "ServiceAccountCredentialRevoked"}: "serviceaccount.credential.revoked",
	{TopicServiceAccount, "ServiceAccountRevoked"}:           "serviceaccount.revoked",

	{TopicTender, "TenderSectionApproved"}: "tender.section.approved",
	{TopicTender, "TenderAccessGranted"}:   "tender.access.granted",
	{TopicTender, "TenderRestricted"}:      "tender.restricted",
	// TND-Q7 (LLD rev 0.40)
	{TopicTender, "TenderAccessRevoked"}:              "tender.access.revoked",
	{TopicTender, "TenderDeliverableApproved"}:        "tender.deliverable.approved",
	{TopicTender, "TenderSubmissionIssued"}:           "tender.submission.issued",
	{TopicTender, "TenderSubmissionResponseReceived"}: "tender.submission.response_received",
	{TopicTender, "TenderDecisionRecorded"}:           "tender.decision.recorded",
	{TopicTender, "TenderGapAccepted"}:                "tender.gap.accepted",
	{TopicTender, "TenderSubmitted"}:                  "tender.submitted",
	{TopicTender, "TenderContracted"}:                 "tender.contracted",
	{TopicTender, "TenderPurged"}:                     "tender.purged",
	{TopicTender, "TenderDocumentPurged"}:             "tender.document.purged",
	{TopicTender, "TenderDeliverableAbandoned"}:       "tender.deliverable.abandoned",
	{TopicTender, "TenderReceived"}:                   "tender.received",
	{TopicTender, "TenderAccepted"}:                   "tender.accepted",
	{TopicTender, "TenderClassified"}:                 "tender.classified",
	{TopicTender, "TenderActivated"}:                  "tender.activated",
	{TopicTender, "TenderHeld"}:                       "tender.held",
	{TopicTender, "TenderResumed"}:                    "tender.resumed",
	{TopicTender, "TenderRevisionStarted"}:            "tender.revision.started",
	{TopicTender, "TenderRejected"}:                   "tender.rejected",
	{TopicTender, "TenderDeclined"}:                   "tender.declined",
	{TopicTender, "TenderWon"}:                        "tender.won",
	{TopicTender, "TenderLost"}:                       "tender.lost",
	{TopicTender, "TenderLapsed"}:                     "tender.lapsed",
	{TopicTender, "TenderWithdrawn"}:                  "tender.withdrawn",
	{TopicTender, "TenderDepartmentsChanged"}:         "tender.departments.changed",
	{TopicTender, "TenderDeadlineMoved"}:              "tender.deadline.moved",
	{TopicTender, "TenderDocumentVersionReceived"}:    "tender.document.version_received",
	{TopicTender, "TenderDocumentClassified"}:         "tender.document.classified",
	{TopicTender, "TenderDocumentRoleCorrected"}:      "tender.document.role_corrected",
	{TopicTender, "TenderDocumentDeleted"}:            "tender.document.deleted",
	{TopicTender, "TenderDocumentRestored"}:           "tender.document.restored",
	{TopicTender, "TenderDocumentQuarantined"}:        "tender.document.quarantined",
	{TopicTender, "TenderAddendumReceived"}:           "tender.addendum.received",
	{TopicTender, "TenderSectionSubmitted"}:           "tender.section.submitted",
	{TopicTender, "TenderSectionReviewed"}:            "tender.section.reviewed",
	{TopicTender, "TenderSectionReturned"}:            "tender.section.returned",
	{TopicTender, "TenderGapRaised"}:                  "tender.gap.raised",
	{TopicTender, "TenderGapResolved"}:                "tender.gap.resolved",
	{TopicTender, "TenderClarificationIssued"}:        "tender.clarification.issued",
	{TopicTender, "TenderClarificationAnswered"}:      "tender.clarification.answered",
	{TopicTender, "TenderRecommendationReady"}:        "tender.recommendation.ready",
	{TopicTender, "TenderGrantRequired"}:              "tender.grant.required",
	{TopicTender, "TenderStageStartFailed"}:           "tender.stage.start_failed",
	{TopicTender, "TenderStageTriggerMet"}:            "tender.stage.trigger_met",
	{TopicTender, "TenderDocumentIndexed"}:            "tender.document.indexed",
	{TopicTender, "TenderKeyInformationExtracted"}:    "tender.key_information.extracted",
	{TopicTender, "TenderKeyInformationReExtracted"}:  "tender.key_information.re_extracted",
	{TopicTender, "TenderDeadlineApproaching"}:        "tender.deadline.approaching",
	{TopicTender, "TenderTenantKeyDestroyed"}:         "tender.tenant_key.destroyed",
	{TopicTender, "TenderTenantExportDownloaded"}:     "tender.tenant_export.downloaded",
	{TopicTender, "TenderTenantExportReady"}:          "tender.tenant_export.ready",
	{TopicTender, "TenderErasureApplied"}:             "tender.erasure.applied",
	{TopicTender, "TenderErasureRequested"}:           "tender.erasure.requested",
	{TopicTender, "TenderOutcomeRecorded"}:            "tender.outcome.recorded",
	{TopicTender, "TenderDetailsChanged"}:             "tender.details_changed",
	{TopicTender, "TenderDeliverableChanged"}:         "tender.deliverable.changed",
	{TopicTender, "TenderSectionSourceRemoved"}:       "tender.section.source_removed",

	{TopicBilling, "TenantPlanChanged"}:           "tenant.plan_changed",
	{TopicBilling, "TenantPaymentPastDue"}:        "tenant.payment_past_due",
	{TopicBilling, "TenantSubscriptionCancelled"}: "tenant.subscription_cancelled",
	{TopicBilling, "TenantReactivated"}:           "tenant.reactivated",
	{TopicBilling, "TenantSeatsChanged"}:          "tenant.seats_changed",          // CD-21: Commercial HLD §9.1
	{TopicBilling, "TenantQuotaAddOnChanged"}:     "billing.token_addon.purchased", // IAM-7: token add-on purchase (CD-55; Commercial HLD §9.4)

	{TopicUsage, "TenantQuotaWarning"}:  "usage.quota.warning",
	{TopicUsage, "TenantQuotaExceeded"}: "usage.quota.exceeded",
	{TopicUsage, "TenantQuotaRestored"}: "usage.quota.restored", // CD-21: new v0.7 event

	{TopicEntitlement, "tenant_entitlements_changed"}: "entitlement.tenant_changed", // CD-21; the wire type (envelope type, SNS EventType, Glue schema name), not the HLD name TenantEntitlementsChanged (rev 0.44)

	{TopicWFWorkflow, "TaskCreated"}:      "workflow.task.created",
	{TopicWFWorkflow, "TaskSLAWarning"}:   "workflow.task.sla_warning",
	{TopicWFWorkflow, "TaskSLABreached"}:  "workflow.task.sla_breached",
	{TopicWFWorkflow, "TaskDeferred"}:     "workflow.task.deferred",
	{TopicWFWorkflow, "TaskReassigned"}:   "workflow.task.reassigned",
	{TopicWFWorkflow, "WorkflowFinished"}: "workflow.finished",

	{TopicWFTemplate, "TemplatePublished"}: "workflow.template.published",

	// llm-generation-events (D-34). Confirmed by HLD v1.60 §9.4: GenerationCompleted/Failed/Cancelled.
	// SectionRegenerated/FactConflictResolved/ArtefactPurged not yet in HLD catalog — pending AI team.
	{TopicLLMGeneration, "GenerationCompleted"}:  "llm.generation.completed",   // confirmed HLD v1.60
	{TopicLLMGeneration, "SectionRegenerated"}:   "llm.section.regenerated",    // pending AI team
	{TopicLLMGeneration, "FactConflictResolved"}: "llm.fact_conflict.resolved", // pending AI team
	{TopicLLMGeneration, "ArtefactPurged"}:       "llm.artefact.purged",        // pending AI team
	{TopicLLMGeneration, "GenerationFailed"}:     "llm.generation.failed",      // confirmed HLD v1.60
	{TopicLLMGeneration, "GenerationCancelled"}:  "llm.generation.cancelled",   // confirmed HLD v1.60
	// llm-index-events (D-34). ArtefactArchived/SectionFlagged not yet in HLD catalog — pending AI team.
	{TopicLLMIndex, "ArtefactArchived"}: "llm.artefact.archived", // pending AI team
	{TopicLLMIndex, "SectionFlagged"}:   "llm.section.flagged",   // pending AI team

	// Decision D-7: Workflow Engine's actual wire types (dotted lowercase,
	// Workflow execution/definition service docs) map to the same entries.
	{TopicWFWorkflow, "workflow.task.created"}:       "workflow.task.created",
	{TopicWFWorkflow, "workflow.task.sla-warning"}:   "workflow.task.sla_warning",
	{TopicWFWorkflow, "workflow.task.sla-breached"}:  "workflow.task.sla_breached",
	{TopicWFWorkflow, "workflow.task.deferred"}:      "workflow.task.deferred",
	{TopicWFWorkflow, "workflow.task.reassigned"}:    "workflow.task.reassigned",
	{TopicWFWorkflow, "workflow.instance.finished"}:  "workflow.finished",
	{TopicWFTemplate, "workflow.template.published"}: "workflow.template.published",
}

// busAliasCount is the number of D-7 alias rows in busTypes (beyond §7.1).
const busAliasCount = 7

// topicDomains names the <domain> of the fail-safe "<domain>.unknown" entry
// for each consumed topic (AL-EVT-4, AL-D9).
var topicDomains = map[string]string{
	TopicAuth: "auth", TopicUser: "user", TopicMembership: "membership", TopicTenant: "tenant",
	TopicDelegation: "delegation", TopicServiceAccount: "serviceaccount", TopicTender: "tender",
	TopicBilling: "billing", TopicUsage: "usage", TopicEntitlement: "entitlement",
	TopicWFWorkflow: "workflow", TopicWFTemplate: "workflow",
	TopicLLMGeneration: "llm", TopicLLMIndex: "llm",
}

// TierFor returns the retention tier of a known entry_type.
func TierFor(entryType string) (RetentionTier, bool) {
	e, ok := entryTypes[entryType]
	return e.tier, ok
}

// IsDirectWriteEntryType reports whether entryType may be written through
// AL-5/AL-6 (decision D-6).
func IsDirectWriteEntryType(entryType string) bool {
	return entryTypes[entryType].directWrite
}

// DirectWriteProducers returns the source_service values entryType is
// restricted to, or nil when any mesh-admitted caller may write it.
func DirectWriteProducers(entryType string) []string {
	p := entryTypes[entryType].producers
	if len(p) == 0 {
		return nil
	}
	return append([]string(nil), p...)
}

// DirectWriteProducerAllowed reports whether sourceService may write
// entryType through AL-5/AL-6: always, unless the type names producers.
func DirectWriteProducerAllowed(entryType, sourceService string) bool {
	p := entryTypes[entryType].producers
	if len(p) == 0 {
		return true
	}
	for _, s := range p {
		if s == sourceService {
			return true
		}
	}
	return false
}

// payloadRefinements override a bus row's entry_type by one payload field,
// for events whose single wire type covers more than one business action.
// Today only Billing's TenantQuotaAddOnChanged: reason "purchase" keeps the
// bus row (billing.token_addon.purchased), reason "refund" is the add-on
// refund (Billing LLD rev 0.8 BIL-ADD-4, BL-OQ-23). Any other or missing
// reason keeps the bus row, so a new reason is never dropped.
var payloadRefinements = map[busKey]struct {
	field string
	byVal map[string]string
}{
	{TopicBilling, "TenantQuotaAddOnChanged"}: {field: "reason", byVal: map[string]string{"refund": "billing.token_addon.refunded"}},
}

// ClassifyBusPayload is ClassifyBus refined by the decoded payload
// (payloadRefinements). BuildBusEntry calls it.
func ClassifyBusPayload(topic, sourceEventType string, payload map[string]any) (entryType string, tier RetentionTier, known bool) {
	entryType, tier, known = ClassifyBus(topic, sourceEventType)
	if !known {
		return entryType, tier, known
	}
	r, ok := payloadRefinements[busKey{topic, sourceEventType}]
	if !ok {
		return entryType, tier, known
	}
	if v := str(payload, r.field); v != "" { // trimmed, as BuildBusEntry's former check was (AU-3)
		if et, ok := r.byVal[v]; ok {
			return et, entryTypes[et].tier, true
		}
	}
	return entryType, tier, known
}

// PayloadRefinedEntryTypes returns the entry types reachable only through
// payloadRefinements (for tests and docs).
func PayloadRefinedEntryTypes() []string {
	var out []string
	for _, r := range payloadRefinements {
		for _, et := range r.byVal {
			out = append(out, et)
		}
	}
	return out
}

// ClassifyBus maps a consumed event to its entry_type and tier. An
// unrecognized type — or a topic outside §7.1 — is never dropped: it is
// classified "<domain>.unknown" at security_3y and known=false, so the
// caller persists it and alarms (AL-EVT-4, AL-D9).
func ClassifyBus(topic, sourceEventType string) (entryType string, tier RetentionTier, known bool) {
	if et, ok := busTypes[busKey{topic, sourceEventType}]; ok {
		return et, entryTypes[et].tier, true
	}
	d, ok := topicDomains[topic]
	if !ok {
		d = "unmapped"
	}
	return d + ".unknown", TierSecurity3y, false
}

// EntryTypes returns every known entry_type (a copy; for tests and docs).
func EntryTypes() map[string]RetentionTier {
	out := make(map[string]RetentionTier, len(entryTypes))
	for k, v := range entryTypes {
		out[k] = v.tier
	}
	return out
}

// BusMapping is one (topic, source_event_type) → entry_type row.
type BusMapping struct{ Topic, SourceEventType, EntryType string }

// BusMappings returns every §7.1 bus row (a copy; for tests and docs).
func BusMappings() []BusMapping {
	out := make([]BusMapping, 0, len(busTypes))
	for k, v := range busTypes {
		out = append(out, BusMapping{Topic: k.topic, SourceEventType: k.sourceType, EntryType: v})
	}
	return out
}

// EventTypeLabel bounds a bus event type for use as a metric label value:
// a type known to the §7.1 taxonomy for its topic is kept, and anything
// else becomes "unknown". A producer can therefore never create unbounded
// label cardinality (Observability Standard: no unbounded labels).
func EventTypeLabel(topic, eventType string) string {
	if _, _, known := ClassifyBus(topic, eventType); known {
		return eventType
	}
	return "unknown"
}
