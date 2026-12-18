package identity

const (
	PermAdminManage       = "admin:manage"
	PermAuditRead         = "audit:read"
	PermFAQRead           = "faq:read"
	PermFAQWrite          = "faq:write"
	PermFAQPublish        = "faq:publish"
	PermConversationRead  = "conversation:read"
	PermHandoffManage     = "handoff:manage"
	PermAnalyticsRead     = "analytics:read"
	PermEvaluationManage  = "evaluation:manage"
	PermIntegrationManage = "integration:manage"
	PermSettingsManage    = "settings:manage"
)

var rolePermissions = map[string][]string{
	"owner": {PermAdminManage, PermAuditRead, PermFAQRead, PermFAQWrite, PermFAQPublish,
		PermConversationRead, PermHandoffManage, PermAnalyticsRead, PermEvaluationManage, PermIntegrationManage, PermSettingsManage},
	"admin": {PermAuditRead, PermFAQRead, PermFAQWrite, PermFAQPublish,
		PermConversationRead, PermHandoffManage, PermAnalyticsRead, PermEvaluationManage, PermIntegrationManage, PermSettingsManage},
	"supervisor": {PermAuditRead, PermFAQRead, PermFAQWrite, PermFAQPublish,
		PermConversationRead, PermHandoffManage, PermAnalyticsRead, PermEvaluationManage},
	"agent":   {PermFAQRead, PermConversationRead, PermHandoffManage},
	"analyst": {PermFAQRead, PermConversationRead, PermAnalyticsRead, PermEvaluationManage, PermAuditRead},
}

func ValidAdminRole(role string) bool {
	_, ok := rolePermissions[role]
	return ok
}

func PermissionsForRole(role string) []string {
	perms := rolePermissions[role]
	out := make([]string, len(perms))
	copy(out, perms)
	return out
}

func HasPermission(role, permission string) bool {
	if permission == "" {
		return true
	}
	for _, p := range rolePermissions[role] {
		if p == permission {
			return true
		}
	}
	return false
}
