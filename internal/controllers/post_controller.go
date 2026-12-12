package controllers

import (
	"social-network-api/internal/models"
	"social-network-api/internal/services"

	"github.com/gin-gonic/gin"
)

type PostController struct {
	postService *services.PostService
}

func (s *PostController) GetPost(c *gin.Context) {
	checkPagination := CheckPagination[models.PostResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.postService.GetByRecommendationPost(checkPagination.Data, GetJWT(c)).Response(c)
}

func (s *PostController) GetPostByID(c *gin.Context) {
	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.postService.GetPostByID(*idRequest.Data, GetJWT(c)).Response(c)
}

func (s *PostController) GetPostsByUser(c *gin.Context) {
	checkPagination := CheckPagination[models.PostResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	s.postService.GetPostsByUser(checkPagination.Data, c.Param("username"), GetJWT(c)).Response(c)
}

func (s *PostController) GetPostsByRePostID(c *gin.Context) {
	checkPagination := CheckPagination[models.PostResponse](c)
	if !checkPagination.Ok() {
		checkPagination.Response(c)
		return
	}

	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.postService.GetPostsByRePostId(checkPagination.Data, *idRequest.Data, GetJWT(c)).Response(c)
}

func (s *PostController) NewPost(c *gin.Context) {
	var request models.PostRequest

	checkRequest := CheckRequest(c, &request)
	if !checkRequest.Ok() {
		checkRequest.Response(c)
		return
	}

	s.postService.NewPost(&request, GetJWT(c)).Response(c)
}

func (s *PostController) MessagePost(c *gin.Context) {
	var request models.MessageRequest

	checkRequest := CheckRequest(c, &request)
	if !checkRequest.Ok() {
		checkRequest.Response(c)
		return
	}

	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.postService.MessagePost(&request, *idRequest.Data, GetJWT(c)).Response(c)
}

func (s *PostController) ReactionPost(c *gin.Context) {
	idRequest := CheckId(c)
	if !idRequest.Ok() {
		idRequest.Response(c)
		return
	}

	s.postService.ReactionPost(*idRequest.Data, GetJWT(c)).Response(c)

}

func NewPostController(postService *services.PostService) *PostController {
	return &PostController{postService: postService}
}
