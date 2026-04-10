package auth

import "testing"

func TestPasswordHashVerify(t *testing.T) {
	h, err := HashPassword("abc123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, "abc123") {
		t.Fatal("must verify")
	}
	if VerifyPassword(h, "zzz") {
		t.Fatal("must fail")
	}
}
