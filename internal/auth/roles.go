// Package auth 提供密码哈希、JWT 与角色权限控制。
package auth

import "fmt"

// Role 是用户角色。
type Role string

// 规格第 1 节的六级角色。
const (
	RoleVisitor           Role = "visitor"
	RoleRegistered        Role = "registered"
	RoleUploader          Role = "uploader"
	RoleCertifiedUploader Role = "certified_uploader"
	RoleReviewer          Role = "reviewer"
	RoleAdmin             Role = "admin"
)

var roleRank = map[Role]int{
	RoleVisitor:           0,
	RoleRegistered:        10,
	RoleUploader:          20,
	RoleCertifiedUploader: 30,
	RoleReviewer:          40,
	RoleAdmin:             50,
}

var roleLabels = map[Role]string{
	RoleVisitor:           "浏览者",
	RoleRegistered:        "注册用户",
	RoleUploader:          "上传者",
	RoleCertifiedUploader: "认证上传者",
	RoleReviewer:          "审核员",
	RoleAdmin:             "管理员",
}

// Valid 判断角色是否合法。
func (r Role) Valid() bool {
	_, ok := roleRank[r]
	return ok
}

// Rank 返回角色权重；非法角色返回 -1。
func (r Role) Rank() int {
	if rank, ok := roleRank[r]; ok {
		return rank
	}
	return -1
}

// Label 返回中文角色名。
func (r Role) Label() string {
	if label, ok := roleLabels[r]; ok {
		return label
	}
	return string(r)
}

// AtLeast 判断 role 是否达到 min 角色层级。
func AtLeast(role, min Role) bool {
	rr, ok := roleRank[role]
	if !ok {
		return false
	}
	mr, ok := roleRank[min]
	if !ok {
		return false
	}
	return rr >= mr
}

// ParseRole 解析角色字符串。
func ParseRole(s string) (Role, error) {
	r := Role(s)
	if !r.Valid() {
		return "", fmt.Errorf("未知角色：%q", s)
	}
	return r, nil
}
