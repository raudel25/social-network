package services

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"social-network-api/internal/models"
)

// concurrently runs f n times at the same time and fails on any non-200.
func concurrently(t *testing.T, n int, f func(i int) int) {
	t.Helper()

	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			statuses[i] = f(i)
		}(i)
	}
	wg.Wait()

	for i, status := range statuses {
		if status != http.StatusOK {
			t.Fatalf("call %d answered %d", i, status)
		}
	}
}

func TestConcurrentReactionsAreAllCounted(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	postID := createPost(t, gormDB, createProfile(t, gormDB, "author"))

	const n = 20
	users := make([]*models.JWTDto, n)
	for i := range users {
		users[i] = createProfile(t, gormDB, fmt.Sprintf("user%d", i))
	}

	concurrently(t, n, func(i int) int {
		return service.ReactionPost(postID, users[i]).Status
	})

	if got := reloadPost(t, gormDB, postID).CantReactions; got != n {
		t.Fatalf("expected %d reactions, counted %d", n, got)
	}
}

func TestConcurrentTogglesOfOneUserKeepTheCounterInSync(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	user := createProfile(t, gormDB, "alice")
	postID := createPost(t, gormDB, user)

	// An even number of toggles ends without a reaction
	concurrently(t, 10, func(int) int {
		return service.ReactionPost(postID, user).Status
	})

	rows := count(t, gormDB, &models.Reaction{}, "post_id = ?", postID)
	counter := reloadPost(t, gormDB, postID).CantReactions
	if rows != 0 || counter != 0 {
		t.Fatalf("expected no reaction, got %d rows and a counter of %d", rows, counter)
	}
}

func TestConcurrentMessagesAreAllCounted(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	user := createProfile(t, gormDB, "alice")
	postID := createPost(t, gormDB, user)

	const n = 20
	concurrently(t, n, func(int) int {
		return service.MessagePost(&models.MessageRequest{}, postID, user).Status
	})

	if got := reloadPost(t, gormDB, postID).CantMessages; got != n {
		t.Fatalf("expected %d messages, counted %d", n, got)
	}
}

func TestRePostCountsAndRollsBack(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	user := createProfile(t, gormDB, "alice")
	postID := createPost(t, gormDB, user)

	if status := service.NewPost(&models.PostRequest{RePostID: &postID}, user).Status; status != http.StatusOK {
		t.Fatalf("expected 200, got %d", status)
	}
	if got := reloadPost(t, gormDB, postID).CantRePosts; got != 1 {
		t.Fatalf("expected 1 repost, counted %d", got)
	}

	missing := uint(9999)
	if status := service.NewPost(&models.PostRequest{RePostID: &missing}, user).Status; status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}
	if status := service.MessagePost(&models.MessageRequest{}, missing, user).Status; status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}

	if n := count(t, gormDB, &models.Post{}, "1 = 1"); n != 2 {
		t.Fatalf("expected 2 posts, got %d", n)
	}
	if n := count(t, gormDB, &models.Message{}, "1 = 1"); n != 0 {
		t.Fatalf("expected no messages, got %d", n)
	}
}

func TestPostNotFound(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)
	user := createProfile(t, gormDB, "alice")

	if status := service.ReactionPost(9999, user).Status; status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}
	if status := service.GetPostByID(9999, user).Status; status != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", status)
	}
}
