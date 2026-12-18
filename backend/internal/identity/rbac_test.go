package identity

import "testing"

func TestAdminRolePermissions(t *testing.T) {
	if !HasPermission("owner", PermAdminManage) {
		t.Fatal("owner must manage administrators")
	}
	if HasPermission("admin", PermAdminManage) {
		t.Fatal("admin must not escalate other administrators")
	}
	if !HasPermission("supervisor", PermFAQPublish) {
		t.Fatal("supervisor must publish FAQ changes")
	}
	if HasPermission("agent", PermFAQWrite) || HasPermission("agent", PermAnalyticsRead) {
		t.Fatal("agent must not edit knowledge or read all analytics")
	}
	if HasPermission("analyst", PermHandoffManage) || !HasPermission("analyst", PermAnalyticsRead) {
		t.Fatal("analyst should be read-only for analytics")
	}
	if ValidAdminRole("customer") {
		t.Fatal("customer is not an admin role")
	}
}
