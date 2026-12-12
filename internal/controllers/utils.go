package controllers

import (
	"social-network-api/internal/pkg"
	"strconv"

	"github.com/gin-gonic/gin"
)

const maxPageLimit = 100

func CheckRequest[T any](c *gin.Context, request *T) *pkg.ApiResponse[T] {
	if err := c.ShouldBindJSON(&request); err != nil {
		return pkg.NewBadRequest[T](err.Error())
	}

	return pkg.NewOk[T](nil)
}

func CheckId(c *gin.Context) *pkg.ApiResponse[uint] {
	id := c.Param("id")
	num, err := strconv.ParseUint(id, 10, 64)

	if err != nil {
		return pkg.NewBadRequest[uint]("Incorrect url")
	}

	finalUint := uint(num)
	return pkg.NewOk(&finalUint)
}

func CheckPagination[T any](c *gin.Context) *pkg.ApiResponse[pkg.Pagination[T]] {
	page, err := strconv.ParseUint(c.Query("page"), 10, 64)
	if err != nil {
		return pkg.NewBadRequest[pkg.Pagination[T]]("Incorrect page")
	}

	limit, err := strconv.ParseUint(c.Query("limit"), 10, 64)
	if err != nil || limit > maxPageLimit {
		return pkg.NewBadRequest[pkg.Pagination[T]]("Incorrect limit")
	}

	return pkg.NewOk(&pkg.Pagination[T]{Page: int(page), Limit: int(limit)})
}
