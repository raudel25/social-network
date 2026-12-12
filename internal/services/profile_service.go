package services

import (
	"errors"
	"fmt"
	"social-network-api/internal/models"
	"social-network-api/internal/pkg"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProfileService struct {
	db *gorm.DB
}

func profileToResponseProfile(id uint, profile *models.Profile) *models.ProfileResponse {
	follow := false
	for _, v := range profile.FollowedBy {
		if v.FollowerProfileID == id {
			follow = true
			break
		}

	}
	return &models.ProfileResponse{
		ID:             profile.ID,
		Name:           profile.Name,
		RichText:       profile.RichText,
		Follow:         follow,
		Username:       profile.User.Username,
		ProfilePhotoID: profile.ProfilePhotoID,
		BannerPhotoID:  profile.BannerPhotoID,
	}
}

func (s *ProfileService) GetByFollowed(pagination *pkg.Pagination[models.ProfileResponse], username string, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
	var followerProfiles []models.Profile

	response := s.GetByUsername(username, jwt)
	if !response.Ok() {
		return pkg.NewApiResponse[pkg.Pagination[models.ProfileResponse]](response.Status, response.Message, nil)
	}

	id := response.Data.ID

	if err := pagination.Count(s.db.Table("follows").Select("*").
		Joins("join profiles on follows.follower_profile_id = profiles.id").
		Where("follows.followed_profile_id =?", id)); err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	if err := s.db.Table("follows").Select("*").
		Joins("join profiles on follows.follower_profile_id = profiles.id").
		Where("follows.followed_profile_id =?", id).Scopes(pagination.Paginate).
		Preload("FollowedBy").Preload("User").
		Find(&followerProfiles).Error; err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var profiles []models.ProfileResponse

	for _, v := range followerProfiles {
		profiles = append(profiles, *profileToResponseProfile(jwt.ID, &v))
	}

	pagination.Rows = profiles

	return pkg.NewOk(pagination)
}

func (s *ProfileService) GetReactionsPost(pagination *pkg.Pagination[models.ProfileResponse], id uint, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
	if err := pagination.Count(s.db.Where("post_id =?", id).Model(&models.Reaction{})); err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var reactions []models.Reaction
	if err := s.db.Where("post_id =?", id).Scopes(pagination.Paginate).
		Preload("Profile").Preload("Profile.User").Preload("Profile.FollowedBy").
		Find(&reactions).Error; err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var profiles []models.ProfileResponse

	for _, v := range reactions {
		profiles = append(profiles, *profileToResponseProfile(jwt.ID, &v.Profile))
	}

	pagination.Rows = profiles

	return pkg.NewOk(pagination)

}

func (s *ProfileService) GetByFollower(pagination *pkg.Pagination[models.ProfileResponse], username string, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
	var followedProfiles []models.Profile

	response := s.GetByUsername(username, jwt)
	if !response.Ok() {
		return pkg.NewApiResponse[pkg.Pagination[models.ProfileResponse]](response.Status, response.Message, nil)
	}

	id := response.Data.ID

	if err := pagination.Count(s.db.Table("follows").Select("*").
		Joins("join profiles on follows.followed_profile_id = profiles.id").
		Where("follows.follower_profile_id =?", id)); err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	if err := s.db.Table("follows").Select("*").
		Joins("join profiles on follows.followed_profile_id = profiles.id").
		Where("follows.follower_profile_id =?", id).
		Scopes(pagination.Paginate).
		Preload("FollowedBy").Preload("User").
		Find(&followedProfiles).Error; err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var profiles []models.ProfileResponse

	for _, v := range followedProfiles {
		profiles = append(profiles, *profileToResponseProfile(jwt.ID, &v))
	}

	pagination.Rows = profiles

	return pkg.NewOk(pagination)
}

func (s *ProfileService) GetByRecommendationProfile(pagination *pkg.Pagination[models.ProfileResponse], jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
	var recommendationProfiles []models.Profile

	query := fmt.Sprintf(`
	SELECT *
	FROM (
		SELECT f.followed_profile_id AS id  
		FROM follows as f
		WHERE 
		EXISTS (
			SELECT 1 FROM follows 
			WHERE follower_profile_id=%d 
			AND followed_profile_id = f.follower_profile_id 
			AND deleted_at IS NULL 
		)
		AND
		NOT EXISTS (
			SELECT 1 FROM follows 
			WHERE follower_profile_id=%d 
			AND followed_profile_id = f.followed_profile_id 
			AND deleted_at IS NULL 
		)
		AND
		f.followed_profile_id <> %d
		AND
		f.deleted_at IS NULL 
		ORDER BY f.followed_profile_id DESC
	) as f
	JOIN profiles ON f.id=profiles.id
	WHERE profiles.deleted_at IS NULL`, jwt.ID, jwt.ID, jwt.ID)

	if err := pagination.CountRaw(s.db, query); err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}
	if err := s.db.Raw(pagination.PaginateRaw(query)).Scan(&recommendationProfiles).Error; err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var profiles []models.ProfileResponse

	for _, v := range recommendationProfiles {
		if err := s.db.Preload("User").Preload("FollowedBy").Find(&v, v.ID).Error; err != nil {
			return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
		}
		profiles = append(profiles, *profileToResponseProfile(jwt.ID, &v))
	}

	pagination.Rows = profiles

	return pkg.NewOk(pagination)
}

func (s *ProfileService) GetByUsername(username string, jwt *models.JWTDto) *pkg.ApiResponse[models.ProfileResponse] {
	var profile models.Profile
	err := s.db.Preload("FollowedBy").Preload("User").Where("username =?", username).Joins("JOIN users ON profiles.user_id = users.id").First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg.NewNotFound[models.ProfileResponse]("Profile not found")
	}
	if err != nil {
		return errorResponse[models.ProfileResponse](err)
	}

	return pkg.NewOk(profileToResponseProfile(jwt.ID, &profile))
}

func (s *ProfileService) EditProfile(request *models.ProfileRequest, jwt *models.JWTDto) *pkg.SingleApiResponse {
	for _, photo := range []struct {
		id      *uint
		message string
	}{{request.ProfilePhotoID, "Profile photo not found"}, {request.BannerPhotoID, "Banner photo not found"}} {
		if photo.id == nil {
			continue
		}
		err := s.db.First(&models.Photo{}, *photo.id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return pkg.NewSingleNotFound(photo.message)
		}
		if err != nil {
			return singleResponse(err)
		}
	}

	result := s.db.Model(&models.Profile{}).Where("id =?", jwt.ID).Updates(&models.Profile{
		Name:           request.Name,
		ProfilePhotoID: request.ProfilePhotoID,
		BannerPhotoID:  request.BannerPhotoID,
		RichText:       request.RichText,
	})
	if result.Error != nil {
		return singleResponse(result.Error)
	}
	if result.RowsAffected == 0 {
		return pkg.NewSingleNotFound("Profile not found")
	}

	return pkg.NewSingleOkSingle()
}

func (s *ProfileService) FollowUnFollow(id uint, jwt *models.JWTDto) *pkg.SingleApiResponse {
	if id == jwt.ID {
		return singleResponse(badRequest("You cannot follow yourself"))
	}

	return singleResponse(s.db.Transaction(func(tx *gorm.DB) error {
		// Lock the followed profile so two concurrent toggles cannot both
		// create the follow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&models.Profile{}, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return notFound("Profile not found")
		}
		if err != nil {
			return err
		}

		result := tx.Where("follower_profile_id =? AND followed_profile_id =?", jwt.ID, id).Delete(&models.Follow{})
		if result.Error != nil || result.RowsAffected > 0 {
			return result.Error
		}

		return tx.Create(&models.Follow{FollowerProfileID: jwt.ID, FollowedProfileID: id}).Error
	}))
}

func NewProfileService(db *gorm.DB) *ProfileService {
	return &ProfileService{db: db}
}

func (s *ProfileService) Search(pagination *pkg.Pagination[models.ProfileResponse], search string, jwt *models.JWTDto) *pkg.ApiResponse[pkg.Pagination[models.ProfileResponse]] {
	q := 5
	searchCondition := "levenshtein(users.username, ?) <= ? OR levenshtein(profiles.name, ?) <= ?"

	if err := pagination.Count(s.db.Table("users").Joins("JOIN profiles on users.id = profiles.user_id").
		Where(searchCondition, search, q, search, q)); err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var searchProfiles []models.Profile

	err := s.db.Table("profiles").Joins("JOIN users on users.id = profiles.user_id").
		Where(searchCondition, search, q, search, q).
		Order(clause.OrderBy{Expression: clause.Expr{
			SQL:                "LEAST(levenshtein(users.username, ?), levenshtein(profiles.name, ?)) ASC",
			Vars:               []interface{}{search, search},
			WithoutParentheses: true,
		}}).
		Scopes(pagination.Paginate).Preload("User").Preload("FollowedBy").Find(&searchProfiles).Error
	if err != nil {
		return errorResponse[pkg.Pagination[models.ProfileResponse]](err)
	}

	var profiles []models.ProfileResponse

	for _, v := range searchProfiles {
		profiles = append(profiles, *profileToResponseProfile(jwt.ID, &v))
	}

	pagination.Rows = profiles

	return pkg.NewOk(pagination)

}
