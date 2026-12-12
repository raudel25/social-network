package services

import (
	"errors"
	"fmt"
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

func (s *PostService) getByRecommendationPost(pagination *pkg.Pagination[models.PostResponse], jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.PostResponse]] {
	var recommendationPosts []models.Post

	query := fmt.Sprintf(`
	SELECT *
	FROM posts
	WHERE 
	EXISTS (SELECT 1 FROM follows WHERE follower_profile_id=%d AND followed_profile_id = profile_id)
	AND 
	NOT EXISTS (SELECT * FROM seen_posts WHERE seen_posts.profile_id=%d AND seen_posts.post_id=posts.id AND created_at < now() - interval '24 hours')`,
		jwt.ID, jwt.ID)

	if err := pagination.CountRaw(s.db, query); err != nil {
		return errorResponse[pkg.Pagination[models.PostResponse]](err)
	}
	if err := s.db.Raw(pagination.PaginateRaw(query)).Scan(&recommendationPosts).Error; err != nil {
		return errorResponse[pkg.Pagination[models.PostResponse]](err)
	}

	var posts []models.PostResponse

	for _, v := range recommendationPosts {
		if err := s.db.Preload("Reactions").Preload("Profile").
			Preload("Profile.User").Preload("Profile.FollowedBy").Find(&v, v.ID).Error; err != nil {
			return errorResponse[pkg.Pagination[models.PostResponse]](err)
		}
		posts = append(posts, *postToResponsePost(jwt.ID, &v))
	}

	pagination.Rows = posts

	return pkg.NewOk(pagination)
}

func (s *PostService) GetByRecommendationPost(pagination *pkg.Pagination[models.PostResponse], jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.PostResponse]] {
	currentPage := s.getByRecommendationPost(pagination, jwt)

	if !currentPage.Ok() || currentPage.Data.Page == 1 {
		return currentPage
	}

	previewPage := s.getByRecommendationPost(&pkg.Pagination[models.PostResponse]{Page: currentPage.Data.Page - 1, Limit: currentPage.Data.Limit}, jwt)

	if previewPage.Ok() {
		for _, v := range previewPage.Data.Rows {
			err := s.db.Where("profile_id =? AND post_id =?", jwt.ID, v.ID).First(&models.SeenPost{}).Error
			if err == nil {
				continue
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return errorResponse[pkg.Pagination[models.PostResponse]](err)
			}

			if err := s.db.Create(&models.SeenPost{ProfileID: jwt.ID, PostID: v.ID}).Error; err != nil {
				return errorResponse[pkg.Pagination[models.PostResponse]](err)
			}
		}
	}

	return currentPage
}

func (s *PostService) GetPostByID(id uint, jwt *models.JWTDto) *pkg.ApiResponse[models.PostResponse] {
	var post models.Post

	err := s.db.Preload("Reactions").Preload("Messages").Preload("Messages.Profile").Preload("Messages.Profile.User").Preload("Profile").
		Preload("Profile.User").Preload("Profile.FollowedBy").First(&post, id).Error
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
	err := s.db.Where(condition, id).Scopes(pagination.Paginate).
		Preload("Reactions").
		Preload("Profile").Preload("Profile.User").Preload("Profile.FollowedBy").
		Preload("RePost").Preload("RePost.Reactions").
		Preload("RePost.Profile").Preload("RePost.Profile.User").Preload("RePost.Profile.FollowedBy").Find(&posts).Error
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
