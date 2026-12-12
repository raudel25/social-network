package services

import (
	"errors"
	"social-network-api/internal/models"
	"social-network-api/internal/pkg"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type PostService struct {
	db *gorm.DB
}

func postToResponsePost(id uint, post *models.Post) *models.PostResponse {
	reaction := false

	for _, v := range post.Reactions {
		if v.ProfileID == id {
			reaction = true
		}
	}

	var rePost *models.PostResponse
	if post.RePost != nil {
		rePost = postToResponsePost(id, post.RePost)
	}

	var messages []models.MessageResponse
	for _, m := range post.Messages {
		messages = append(messages, models.MessageResponse{ID: m.ID, RichText: m.RichText, Profile: *profileToResponseProfile(id, &m.Profile), Date: m.CreatedAt})
	}

	return &models.PostResponse{
		ID:            post.ID,
		Profile:       *profileToResponseProfile(id, &post.Profile),
		RichText:      post.RichText,
		Reaction:      reaction,
		CantReactions: post.CantReactions,
		CantMessages:  post.CantMessages,
		CantRePosts:   post.CantRePosts,
		RePost:        rePost,
		PhotoID:       post.PhotoID,
		Messages:      messages,
		Date:          post.CreatedAt,
	}
}

// withPostPreloads loads what postToResponsePost needs, in one query per
// association for the whole list. Of the reactions and follows it only loads
// the viewer's, which is all the response uses (did I react, do I follow).
func withPostPreloads(db *gorm.DB, viewerID uint) *gorm.DB {
	db = db.Preload("Profile").Preload("Profile.User").
		Preload("RePost").Preload("RePost.Profile").Preload("RePost.Profile.User")

	for _, prefix := range []string{"", "RePost."} {
		db = db.Preload(prefix+"Reactions", "profile_id = ?", viewerID).
			Preload(prefix+"Profile.FollowedBy", "follower_profile_id = ?", viewerID)
	}

	return db
}

// GetFeed returns the posts of the viewer and of the profiles they follow
// that they have not seen yet, newest first, and marks them as seen. Pages
// are read with a cursor (the id of the last post of the previous page) so
// posts published while the viewer scrolls never shift or repeat a page:
// they show up when the feed is loaded again.
func (s *PostService) GetFeed(cursor *uint, limit int, jwt *models.JWTDto) *pkg.ApiResponse[pkg.CursorPage[models.PostResponse]] {
	query := s.db.
		Where(`posts.profile_id = ? OR EXISTS (
			SELECT 1 FROM follows
			WHERE follows.follower_profile_id = ? AND follows.followed_profile_id = posts.profile_id
			AND follows.deleted_at IS NULL)`, jwt.ID, jwt.ID).
		Where(`NOT EXISTS (
			SELECT 1 FROM seen_posts
			WHERE seen_posts.profile_id = ? AND seen_posts.post_id = posts.id
			AND seen_posts.deleted_at IS NULL)`, jwt.ID)
	if cursor != nil {
		query = query.Where("posts.id < ?", *cursor)
	}

	// One more than the limit tells whether there is a next page
	var posts []models.Post
	if err := withPostPreloads(query, jwt.ID).Order("posts.id DESC").Limit(limit + 1).Find(&posts).Error; err != nil {
		return errorResponse[pkg.CursorPage[models.PostResponse]](err)
	}

	page := pkg.CursorPage[models.PostResponse]{Rows: []models.PostResponse{}}
	if len(posts) > limit {
		posts = posts[:limit]
		page.NextCursor = &posts[limit-1].ID
	}

	if len(posts) > 0 {
		seen := make([]models.SeenPost, len(posts))
		for i, post := range posts {
			seen[i] = models.SeenPost{ProfileID: jwt.ID, PostID: post.ID}
		}
		if err := s.db.Create(&seen).Error; err != nil {
			return errorResponse[pkg.CursorPage[models.PostResponse]](err)
		}
	}

	for _, post := range posts {
		page.Rows = append(page.Rows, *postToResponsePost(jwt.ID, &post))
	}

	return pkg.NewOk(&page)
}

func (s *PostService) GetPostByID(id uint, jwt *models.JWTDto) *pkg.ApiResponse[models.PostResponse] {
	var post models.Post

	err := withPostPreloads(s.db, jwt.ID).
		Preload("Messages", func(db *gorm.DB) *gorm.DB { return db.Order("messages.id") }).
		Preload("Messages.Profile").Preload("Messages.Profile.User").
		First(&post, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg.NewNotFound[models.PostResponse]("Not found post")
	}
	if err != nil {
		return errorResponse[models.PostResponse](err)
	}

	return pkg.NewOk(postToResponsePost(jwt.ID, &post))
}

func (s *PostService) GetPostsByUser(pagination *pkg.Pagination[models.PostResponse], username string, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.PostResponse]] {
	var profile models.Profile
	err := s.db.Preload("User").Where("username =?", username).Joins("JOIN users ON profiles.user_id = users.id").First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg.NewNotFound[pkg.Pagination[models.PostResponse]]("Profile not found")
	}
	if err != nil {
		return errorResponse[pkg.Pagination[models.PostResponse]](err)
	}

	return s.getPostsWhere(pagination, jwt, "profile_id =?", profile.ID)
}

func (s *PostService) GetPostsByRePostId(pagination *pkg.Pagination[models.PostResponse], id uint, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.PostResponse]] {
	return s.getPostsWhere(pagination, jwt, "re_post_id =?", id)
}

func (s *PostService) getPostsWhere(pagination *pkg.Pagination[models.PostResponse], jwt *models.JWTDto, condition string, id uint) *pkg.ApiResponse[pkg.Pagination[models.PostResponse]] {
	if err := pagination.Count(s.db.Where(condition, id).Model(&models.Post{})); err != nil {
		return errorResponse[pkg.Pagination[models.PostResponse]](err)
	}

	var posts []models.Post
	err := withPostPreloads(s.db.Where(condition, id), jwt.ID).
		Order("posts.id DESC").Scopes(pagination.Paginate).Find(&posts).Error
	if err != nil {
		return errorResponse[pkg.Pagination[models.PostResponse]](err)
	}

	var response []models.PostResponse

	for _, v := range posts {
		response = append(response, *postToResponsePost(jwt.ID, &v))
	}

	pagination.Rows = response

	return pkg.NewOk(pagination)
}

// incrementCounter adds delta to a counter column of a post in one UPDATE,
// so concurrent requests never lose an increment.
func incrementCounter(tx *gorm.DB, postID uint, column string, delta int) error {
	result := tx.Model(&models.Post{}).Where("id = ?", postID).
		Update(column, gorm.Expr(column+" + ?", delta))
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return notFound("Post not found")
	}

	return nil
}

func (s *PostService) NewPost(request *models.PostRequest, jwt *models.JWTDto) *pkg.SingleApiResponse {
	return singleResponse(s.db.Transaction(func(tx *gorm.DB) error {
		if request.PhotoID != nil {
			err := tx.First(&models.Photo{}, *request.PhotoID).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return notFound("Photo not found")
			}
			if err != nil {
				return err
			}
		}

		if request.RePostID != nil {
			if err := incrementCounter(tx, *request.RePostID, "cant_re_posts", 1); err != nil {
				return err
			}
		}

		return tx.Create(&models.Post{ProfileID: jwt.ID, PhotoID: request.PhotoID, RePostID: request.RePostID, RichText: request.RichText}).Error
	}))
}

func (s *PostService) MessagePost(request *models.MessageRequest, id uint, jwt *models.JWTDto) *pkg.SingleApiResponse {
	return singleResponse(s.db.Transaction(func(tx *gorm.DB) error {
		if err := incrementCounter(tx, id, "cant_messages", 1); err != nil {
			return err
		}

		return tx.Create(&models.Message{ProfileID: jwt.ID, RichText: request.RichText, PostID: id}).Error
	}))
}

func (s *PostService) ReactionPost(id uint, jwt *models.JWTDto) *pkg.SingleApiResponse {
	return singleResponse(s.db.Transaction(func(tx *gorm.DB) error {
		// Lock the post so two concurrent toggles of the same user cannot both
		// see "no reaction" and create it twice
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&models.Post{}, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return notFound("Post not found")
		}
		if err != nil {
			return err
		}

		result := tx.Where("profile_id =? AND post_id =?", jwt.ID, id).Delete(&models.Reaction{})
		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected > 0 {
			return incrementCounter(tx, id, "cant_reactions", -1)
		}

		if err := tx.Create(&models.Reaction{ProfileID: jwt.ID, PostID: id}).Error; err != nil {
			return err
		}
		return incrementCounter(tx, id, "cant_reactions", 1)
	}))
}

func NewPostService(db *gorm.DB) *PostService {
	return &PostService{db: db}
}
