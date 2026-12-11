package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/auth"
	"github.com/futrx-com/remote.futrx.com/internal/features/auth/service"
	"strings"
	"testing"
)

func TestPasswordHashRoundTrip(t *testing.T) {
	password := "correct horse battery staple"
	first, err := service.HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	second, err := service.HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword second: %v", err)
	}
	if first == second {
		t.Fatal("password hashes reused a salt")
	}
	if strings.Contains(first, password) {
		t.Fatal("password hash contains the plaintext password")
	}
	if ok, err := service.VerifyPassword(first, password); err != nil || !ok {
		t.Fatalf("VerifyPassword(correct) = (%v, %v)", ok, err)
	}
	if ok, err := service.VerifyPassword(first, "wrong password"); err != nil || ok {
		t.Fatalf("VerifyPassword(wrong) = (%v, %v)", ok, err)
	}
}

func TestPasswordPolicy(t *testing.T) {
	if _, err := service.HashPassword("too-short"); err != auth.ErrPasswordTooShort {
		t.Fatalf("short password error = %v", err)
	}
	if _, err := service.HashPassword(strings.Repeat("x", auth.PasswordMaxBytes+1)); err != auth.ErrPasswordTooLong {
		t.Fatalf("long password error = %v", err)
	}
}
