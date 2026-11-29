package auth

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const tokenIssuer = "armed"

// ErrInvalidToken 表示登录凭证无效或已过期。
var ErrInvalidToken = errors.New("登录凭证无效或已过期")

// Claims 是 JWT 载荷。
type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

// UserID 返回凭证对应的用户 ID。
func (c *Claims) UserID() (int64, error) {
	return strconv.ParseInt(c.Subject, 10, 64)
}

// Manager 负责签发与解析 JWT。
type Manager struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// NewManager 创建 JWT 管理器。
func NewManager(secret string, ttl time.Duration) *Manager {
	return &Manager{
		secret: []byte(secret),
		ttl:    ttl,
		now:    time.Now,
	}
}

// TTL 返回凭证有效期。
func (m *Manager) TTL() time.Duration { return m.ttl }

// Issue 签发用户凭证，返回 token 与过期时间。
func (m *Manager) Issue(userID int64, role Role) (string, time.Time, error) {
	if userID <= 0 {
		return "", time.Time{}, fmt.Errorf("用户 ID 必须为正数")
	}
	if !role.Valid() {
		return "", time.Time{}, fmt.Errorf("未知角色：%q", role)
	}
	now := m.now()
	expires := now.Add(m.ttl)
	claims := Claims{
		Role: string(role),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   strconv.FormatInt(userID, 10),
			ExpiresAt: jwt.NewNumericDate(expires),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now.Add(-5 * time.Second)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("签发登录凭证失败：%w", err)
	}
	return signed, expires, nil
}

// Parse 解析并校验用户凭证。
func (m *Manager) Parse(raw string) (*Claims, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, ErrInvalidToken
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, ErrInvalidToken
		}
		return m.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30*time.Second),
	)
	if err != nil || token == nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	if !Role(claims.Role).Valid() {
		return nil, ErrInvalidToken
	}
	userID, err := claims.UserID()
	if err != nil || userID <= 0 {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
