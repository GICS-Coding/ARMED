package auth

import (
	"strings"
	"testing"
	"time"
)

func testManager() *Manager {
	return NewManager(strings.Repeat("k", 32), time.Hour)
}

func TestJWTIssueAndParse(t *testing.T) {
	m := testManager()
	token, expires, err := m.Issue(42, RoleAdmin)
	if err != nil {
		t.Fatalf("Issue 返回错误：%v", err)
	}
	if token == "" {
		t.Fatal("token 为空")
	}
	if !expires.After(time.Now()) {
		t.Error("过期时间应在未来")
	}
	claims, err := m.Parse(token)
	if err != nil {
		t.Fatalf("Parse 返回错误：%v", err)
	}
	if claims.Role != string(RoleAdmin) {
		t.Errorf("Role = %q", claims.Role)
	}
	userID, err := claims.UserID()
	if err != nil || userID != 42 {
		t.Errorf("UserID = %d, err = %v", userID, err)
	}
}

func TestJWTRejectsWrongSecret(t *testing.T) {
	m := testManager()
	token, _, err := m.Issue(1, RoleRegistered)
	if err != nil {
		t.Fatalf("Issue 返回错误：%v", err)
	}
	other := NewManager(strings.Repeat("z", 32), time.Hour)
	if _, err := other.Parse(token); err == nil {
		t.Error("使用不同密钥解析应失败")
	}
}

func TestJWTRejectsExpired(t *testing.T) {
	m := NewManager(strings.Repeat("k", 32), -2*time.Minute)
	token, _, err := m.Issue(1, RoleRegistered)
	if err != nil {
		t.Fatalf("Issue 返回错误：%v", err)
	}
	if _, err := m.Parse(token); err == nil {
		t.Error("过期 token 应被拒绝")
	}
}

func TestJWTRejectsTampered(t *testing.T) {
	m := testManager()
	token, _, err := m.Issue(1, RoleRegistered)
	if err != nil {
		t.Fatalf("Issue 返回错误：%v", err)
	}
	if _, err := m.Parse(token + "x"); err == nil {
		t.Error("被篡改的 token 应被拒绝")
	}
	if _, err := m.Parse(""); err == nil {
		t.Error("空 token 应被拒绝")
	}
}

func TestJWTRejectsInvalidRole(t *testing.T) {
	m := testManager()
	if _, _, err := m.Issue(1, Role("wizard")); err == nil {
		t.Error("非法角色签发应失败")
	}
}
