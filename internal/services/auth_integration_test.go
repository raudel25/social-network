package services

import (
	"net/http"
	"testing"

	"social-network-api/internal/models"
)

func TestRegisterAndLogin(t *testing.T) {
	gormDB := setupDB(t)
	service := NewAuthService(gormDB, NewJwtService("test-secret"))

	register := func(username, email string) int {
		return service.Register(&models.RegisterRequest{Username: username, Email: email, Password: "password1", Name: username}).Status
	}

	if status := register("alice", "alice@example.com"); status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
	if status := register("alice", "other@example.com"); status != http.StatusConflict {
		t.Fatalf("repeated username: expected 409, got %d", status)
	}
	if status := register("other", "alice@example.com"); status != http.StatusConflict {
		t.Fatalf("repeated email: expected 409, got %d", status)
	}
	if n := count(t, gormDB, &models.Profile{}, "1 = 1"); n != 1 {
		t.Fatalf("expected 1 profile, got %d", n)
	}

	login := func(username, password string) int {
		return service.Login(&models.LoginRequest{Username: username, Password: password}).Status
	}

	if status := login("alice@example.com", "password1"); status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
	if status := login("alice", "wrong-password"); status != http.StatusUnauthorized {
		t.Fatalf("wrong password: expected 401, got %d", status)
	}
	if status := login("nobody", "password1"); status != http.StatusUnauthorized {
		t.Fatalf("unknown user: expected 401, got %d", status)
	}
}
