package auth

import "testing"

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword 返回错误：%v", err)
	}
	if hash == "correct horse battery staple" {
		t.Fatal("哈希不应等于明文")
	}
	if !CheckPassword(hash, "correct horse battery staple") {
		t.Error("正确密码校验失败")
	}
	if CheckPassword(hash, "wrong password") {
		t.Error("错误密码不应通过校验")
	}
	if CheckPassword("not-a-bcrypt-hash", "anything") {
		t.Error("非法哈希不应通过校验")
	}
}
