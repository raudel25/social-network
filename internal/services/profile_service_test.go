package services

import (
	"fmt"
	"net/http"
	"testing"

	"social-network-api/internal/models"
	"social-network-api/internal/pkg"
)

func TestConcurrentFollowTogglesKeepOneFollowAtMost(t *testing.T) {
	gormDB := setupDB(t)
	service := NewProfileService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	bob := createProfile(t, gormDB, "bob")

	// An odd number of toggles ends following, with exactly one row
	concurrently(t, 11, func(int) int {
		return service.FollowUnFollow(bob.ID, alice).Status
	})

	if n := count(t, gormDB, &models.Follow{}, "follower_profile_id = ? AND followed_profile_id = ?", alice.ID, bob.ID); n != 1 {
		t.Fatalf("expected 1 follow, got %d", n)
	}
}

func TestFollowRejectsYourselfAndMissingProfiles(t *testing.T) {
	gormDB := setupDB(t)
	service := NewProfileService(gormDB)
	alice := createProfile(t, gormDB, "alice")

	if status := service.FollowUnFollow(alice.ID, alice).Status; status != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", status)
	}
	if status := service.FollowUnFollow(9999, alice).Status; status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}
}

func TestSearchTreatsTheTextAsAValue(t *testing.T) {
	gormDB := setupDB(t)
	service := NewProfileService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	createProfile(t, gormDB, "bob")

	search := func(text string) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
		return service.Search(&pkg.Pagination[models.ProfileResponse]{Page: 1, Limit: 10}, text, alice)
	}

	response := search("alce")
	if !response.Ok() || len(response.Data.Rows) == 0 || response.Data.Rows[0].Username != "alice" {
		t.Fatalf("expected alice first, got %+v", response)
	}

	for _, injection := range []string{
		"x') <= 100 OR 1=1 --",
		"'; DROP TABLE users; --",
	} {
		response := search(injection)
		if !response.Ok() {
			t.Fatalf("search %q answered %d", injection, response.Status)
		}
		if len(response.Data.Rows) != 0 {
			t.Fatalf("search %q returned %d profiles", injection, len(response.Data.Rows))
		}
	}

	if n := count(t, gormDB, &models.User{}, "1 = 1"); n != 2 {
		t.Fatalf("expected 2 users, got %d", n)
	}
}

func TestPaginationCountsEveryPage(t *testing.T) {
	gormDB := setupDB(t)
	service := NewProfileService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	for i := 0; i < 5; i++ {
		follower := createProfile(t, gormDB, fmt.Sprintf("follower%d", i))
		if status := service.FollowUnFollow(alice.ID, follower).Status; status != http.StatusOK {
			t.Fatalf("expected 200, got %d", status)
		}
	}

	response := service.GetByFollowed(&pkg.Pagination[models.ProfileResponse]{Page: 2, Limit: 2}, "alice", alice)
	if !response.Ok() {
		t.Fatalf("expected 200, got %d", response.Status)
	}
	if response.Data.TotalRows != 5 || response.Data.TotalPages != 3 || len(response.Data.Rows) != 2 {
		t.Fatalf("unexpected page: %+v", response.Data)
	}
}
