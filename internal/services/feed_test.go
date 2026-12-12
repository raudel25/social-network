package services

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"social-network-api/internal/models"
	"social-network-api/internal/pkg"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func readFeed(t *testing.T, service *PostService, cursor *uint, limit int, viewer *models.JWTDto) *pkg.CursorPage[models.PostResponse] {
	t.Helper()

	response := service.GetFeed(cursor, limit, viewer)
	if !response.Ok() {
		t.Fatalf("feed answered %d: %s", response.Status, response.Message)
	}

	return response.Data
}

func ids(rows []models.PostResponse) []uint {
	result := []uint{}
	for _, row := range rows {
		result = append(result, row.ID)
	}
	return result
}

func follow(t *testing.T, gormDB *gorm.DB, follower, followed *models.JWTDto) {
	t.Helper()

	if status := NewProfileService(gormDB).FollowUnFollow(followed.ID, follower).Status; status != 200 {
		t.Fatalf("follow answered %d", status)
	}
}

func TestFeedHasOwnAndFollowedPostsNewestFirst(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	bob := createProfile(t, gormDB, "bob")
	carol := createProfile(t, gormDB, "carol")
	stranger := createProfile(t, gormDB, "stranger")

	follow(t, gormDB, alice, bob)
	follow(t, gormDB, alice, carol)
	follow(t, gormDB, alice, carol) // unfollow: a soft deleted follow

	own := createPost(t, gormDB, alice)
	fromBob := createPost(t, gormDB, bob)
	createPost(t, gormDB, carol)
	createPost(t, gormDB, stranger)
	deleted := createPost(t, gormDB, bob)
	if err := gormDB.Delete(&models.Post{}, deleted).Error; err != nil {
		t.Fatal(err)
	}

	page := readFeed(t, service, nil, 10, alice)

	if got, want := fmt.Sprint(ids(page.Rows)), fmt.Sprint([]uint{fromBob, own}); got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
	if page.NextCursor != nil {
		t.Fatalf("expected the last page, got cursor %d", *page.NextCursor)
	}
}

func TestFeedPagesWithACursorAndNeverRepeats(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	bob := createProfile(t, gormDB, "bob")
	follow(t, gormDB, alice, bob)

	for i := 0; i < 25; i++ {
		createPost(t, gormDB, bob)
	}

	first := readFeed(t, service, nil, 10, alice)
	if len(first.Rows) != 10 || first.NextCursor == nil {
		t.Fatalf("unexpected first page: %v, cursor %v", ids(first.Rows), first.NextCursor)
	}

	// Published while alice scrolls: it must not shift the next pages
	published := createPost(t, gormDB, bob)

	second := readFeed(t, service, first.NextCursor, 10, alice)
	third := readFeed(t, service, second.NextCursor, 10, alice)
	if len(second.Rows) != 10 || len(third.Rows) != 5 || third.NextCursor != nil {
		t.Fatalf("unexpected pages: %d and %d rows, last cursor %v", len(second.Rows), len(third.Rows), third.NextCursor)
	}

	all := append(append(ids(first.Rows), ids(second.Rows)...), ids(third.Rows)...)
	for i := 1; i < len(all); i++ {
		if all[i] >= all[i-1] {
			t.Fatalf("not strictly newest first: %v", all)
		}
	}

	// Loading the feed again starts from the newest post, the one published
	// while alice scrolled, followed by the first page she already read
	again := readFeed(t, service, nil, 10, alice)
	want := append([]uint{published}, ids(first.Rows)[:9]...)
	if got := ids(again.Rows); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

// Reading the feed must not change it: a reload, another tab or another
// device show the same posts.
func TestFeedReadTwiceIsTheSame(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	bob := createProfile(t, gormDB, "bob")
	follow(t, gormDB, alice, bob)
	own := createPost(t, gormDB, alice)
	fromBob := createPost(t, gormDB, bob)

	first := readFeed(t, service, nil, 10, alice)
	second := readFeed(t, service, nil, 10, alice)

	want := fmt.Sprint([]uint{fromBob, own})
	if got := fmt.Sprint(ids(first.Rows)); got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
	if got := fmt.Sprint(ids(second.Rows)); got != want {
		t.Fatalf("read again: expected %s, got %s", want, got)
	}
}

func TestFeedRePostsCarryTheOriginal(t *testing.T) {
	gormDB := setupDB(t)
	service := NewPostService(gormDB)

	alice := createProfile(t, gormDB, "alice")
	bob := createProfile(t, gormDB, "bob")
	follow(t, gormDB, alice, bob)

	original := createPost(t, gormDB, alice)
	if status := service.ReactionPost(original, alice).Status; status != 200 {
		t.Fatalf("reaction answered %d", status)
	}
	if status := service.NewPost(&models.PostRequest{RePostID: &original}, bob).Status; status != 200 {
		t.Fatalf("repost answered %d", status)
	}

	rows := readFeed(t, service, nil, 10, alice).Rows
	rePost := rows[0].RePost
	if rePost == nil || rePost.ID != original {
		t.Fatalf("expected the repost of %d first, got %+v", original, rows[0])
	}
	if !rePost.Reaction || rePost.Profile.Username != "alice" {
		t.Fatalf("the original lost its viewer data: %+v", rePost)
	}
	if !rows[0].Profile.Follow {
		t.Fatalf("alice follows bob, got %+v", rows[0].Profile)
	}
}

// countingLogger counts the SQL statements run through it.
type countingLogger struct {
	logger.Interface
	queries atomic.Int64
}

func (l *countingLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	l.queries.Add(1)
}

func feedQueries(t *testing.T, posts int) int64 {
	t.Helper()
	gormDB := setupDB(t)

	alice := createProfile(t, gormDB, "alice")
	for i := 0; i < posts; i++ {
		author := createProfile(t, gormDB, fmt.Sprintf("author%d", i))
		follow(t, gormDB, alice, author)
		post := createPost(t, gormDB, author)
		if status := NewPostService(gormDB).ReactionPost(post, author).Status; status != 200 {
			t.Fatalf("reaction answered %d", status)
		}
	}

	counter := &countingLogger{Interface: logger.Discard}
	service := NewPostService(gormDB.Session(&gorm.Session{Logger: counter}))
	if got := len(readFeed(t, service, nil, 50, alice).Rows); got != posts {
		t.Fatalf("expected %d posts, got %d", posts, got)
	}

	return counter.queries.Load()
}

func TestFeedQueriesDoNotGrowWithThePosts(t *testing.T) {
	few, many := feedQueries(t, 3), feedQueries(t, 30)
	if few != many {
		t.Fatalf("3 posts took %d queries and 30 took %d", few, many)
	}
}
