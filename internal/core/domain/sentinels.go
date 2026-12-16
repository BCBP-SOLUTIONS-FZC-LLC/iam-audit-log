package domain

// Reserved sentinels (LLD §10.3, §25) — platform-wide frozen values every
// IAM service recognizes on sight. Kept as canonical strings so this package
// stays standard-library-only (LLD §3.2); adapters parse them.
const (
	// IAMSystemActorID is the reserved iam-system principal — crons,
	// cascade consumers, internal provisioning, and every mesh-internal
	// caller.
	IAMSystemActorID = "00000000-0000-0000-0000-0000000000a1"

	// CommercialSystemActorID is the reserved commercial-system principal
	// (Commercial HLD CD-19), canonical across IAM. An automated Commercial
	// action is recorded as actor {service_account, CommercialSystemActorID}
	// (D-25); x-user-id may carry it or the literal "commercial-system".
	CommercialSystemActorID = "00000000-0000-0000-0000-0000000000c1"

	// NotificationSystemActorID is the reserved notification-system principal
	// (C-IAM-12); x-user-id may carry it or the literal "notification-system".
	NotificationSystemActorID = "00000000-0000-0000-0000-0000000000e1"

	// NotificationSettingEntryType is the entry type for tenant notification
	// settings changes. notification-system role may write this on AL-5
	// (rev 0.49, C-IAM-12).
	NotificationSettingEntryType = "config.tenant_setting.changed"

	// EmailSuppressionRemovedEntryType is the entry type for email suppression
	// removals (O-3 DELETE, NA-OQ-3). notification-system role may write this
	// on AL-5 (rev 0.52); producer-restricted to notification-api.
	EmailSuppressionRemovedEntryType = "email.suppression_removed"

	// Integration lifecycle entry types (NA-OQ-4; rev 0.53). Producer-restricted
	// to notification-api; notification-system role required on AL-5.
	SlackIntegrationInstalledEntryType   = "config.integration.slack.installed"
	SlackIntegrationUninstalledEntryType = "config.integration.slack.uninstalled"
	TeamsIntegrationInstalledEntryType   = "config.integration.teams.installed"
	TeamsIntegrationUninstalledEntryType = "config.integration.teams.uninstalled"

	// PlatformTenantID is the reserved platform_tenant tenant_id for
	// direct-write entries describing a platform-wide change (AL-D14). It is
	// an ordinary UUID to RLS; no real tenant is ever assigned it.
	PlatformTenantID = "00000000-0000-0000-0000-0000000000b1"
)

// IsNotificationSystemEntryType reports whether et is one of the entry types
// the notification-system role may write on AL-5 (rev 0.49/0.52/0.53).
func IsNotificationSystemEntryType(et string) bool {
	switch et {
	case NotificationSettingEntryType,
		EmailSuppressionRemovedEntryType,
		SlackIntegrationInstalledEntryType,
		SlackIntegrationUninstalledEntryType,
		TeamsIntegrationInstalledEntryType,
		TeamsIntegrationUninstalledEntryType:
		return true
	}
	return false
}
