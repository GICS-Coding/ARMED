package auth

import "testing"

func TestRoleAtLeast(t *testing.T) {
	cases := []struct {
		role Role
		min  Role
		want bool
	}{
		{RoleAdmin, RoleVisitor, true},
		{RoleAdmin, RoleAdmin, true},
		{RoleReviewer, RoleAdmin, false},
		{RoleUploader, RoleRegistered, true},
		{RoleCertifiedUploader, RoleReviewer, false},
		{RoleVisitor, RoleRegistered, false},
		{Role("unknown"), RoleVisitor, false},
	}
	for _, tc := range cases {
		if got := AtLeast(tc.role, tc.min); got != tc.want {
			t.Errorf("AtLeast(%q, %q) = %v，期望 %v", tc.role, tc.min, got, tc.want)
		}
	}
}

func TestRoleLabels(t *testing.T) {
	if got := RoleAdmin.Label(); got != "管理员" {
		t.Errorf("RoleAdmin.Label() = %q", got)
	}
	if got := Role("mystery").Label(); got != "mystery" {
		t.Errorf("未知角色 Label() = %q", got)
	}
	if _, err := ParseRole("admin"); err != nil {
		t.Errorf("ParseRole(admin) 返回错误：%v", err)
	}
	if _, err := ParseRole("wizard"); err == nil {
		t.Error("ParseRole(wizard) 应返回错误")
	}
}
