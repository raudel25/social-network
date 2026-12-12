package controllers

import (
	"social-network-api/internal/models"
	"social-network-api/internal/services"

	"github.com/gin-gonic/gin"
)

type ProfileController struct {
	profileService *services.ProfileService
}

func (s *ProfileController) GetProfiles(c *gin.Context) {
	checkPagination := CheckPagination[models.ProfileResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.profileService.GetByRecommendationProfile(checkPagination.Data, GetJWT(c)).Response(c)
}

func (s *ProfileController) GetByFollowed(c *gin.Context) {
	checkPagination := CheckPagination[models.ProfileResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.profileService.GetByFollowed(checkPagination.Data, c.Param("username"), GetJWT(c)).Response(c)
}

func (s *ProfileController) GetByFollower(c *gin.Context) {
	checkPagination := CheckPagination[models.ProfileResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.profileService.GetByFollower(checkPagination.Data, c.Param("username"), GetJWT(c)).Response(c)
}

func (s *ProfileController) GetReactionsPost(c *gin.Context) {
	checkPagination := CheckPagination[models.ProfileResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.profileService.GetReactionsPost(checkPagination.Data, *idRequest.Data, GetJWT(c)).Response(c)
}

func (s *ProfileController) GetSearch(c *gin.Context) {
	checkPagination := CheckPagination[models.ProfileResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.profileService.Search(checkPagination.Data, c.Query("search"), GetJWT(c)).Response(c)
}

func (s *ProfileController) GetByUsername(c *gin.Context) {
	s.profileService.GetByUsername(c.Param("username"), GetJWT(c)).Response(c)
}

func (s *ProfileController) EditProfile(c *gin.Context) {
	var request models.ProfileRequest

	checkRequest := CheckRequest(c, &request)
	if !checkRequest.Ok() {
		checkRequest.Response(c)
		return
	}

	s.profileService.EditProfile(&request, GetJWT(c)).Response(c)
}

func (s *ProfileController) FollowUnFollow(c *gin.Context) {
	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.profileService.FollowUnFollow(*idRequest.Data, GetJWT(c)).Response(c)
}

func NewProfileController(profileService *services.ProfileService) *ProfileController {
	return &ProfileController{profileService: profileService}
}
