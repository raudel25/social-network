package services

import (
	"testing"

	"golang.org/x/crypto/bcrypt"
)

// Login compares against dummyPasswordHash when the user does not exist; with
// a different cost the response time would tell which users exist.
func TestDummyPasswordHashHasTheSameCost(t *testing.T) {
	hash, err := HashPassword("password")
	if err != nil {
		t.Fatal(err)
	}

	realCost, _ := bcrypt.Cost([]byte(hash))
	dummyCost, err := bcrypt.Cost([]byte(dummyPasswordHash))
	if err != nil {
		t.Fatalf("dummyPasswordHash is not a bcrypt hash: %s", err)
	}

	if realCost != dummyCost {
		t.Fatalf("expected cost %d, got %d", realCost, dummyCost)
	}
}
