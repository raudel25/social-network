package controllers

import (
	"net/http"
	"social-network-api/internal/models"
	"social-network-api/internal/pkg"
	"social-network-api/internal/services"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const jwtContextKey = "jwt"

func AuthMiddleware(jwtService *services.JWTService) gin.HandlerFunc {
	return func(c *gin.Context) {
		dto, ok := parseToken(c.GetHeader("Authorization"), jwtService)
		if !ok {
			pkg.NewSingleApiResponse(http.StatusUnauthorized, "Invalid token").Response(c)
			c.Abort()
			return
		}

		c.Set(jwtContextKey, dto)
		c.Next()
	}
}

// GetJWT returns the claims stored by AuthMiddleware. It must only be called
// from handlers registered behind the middleware.
func GetJWT(c *gin.Context) *models.JWTDto {
	return c.MustGet(jwtContextKey).(*models.JWTDto)
}

func parseToken(header string, jwtService *services.JWTService) (*models.JWTDto, bool) {
	tokenString := strings.TrimPrefix(header, "Bearer ")

	token, err := jwtService.CheckJWT(tokenString)
	if err != nil {
		return nil, false
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, false
	}

	id, ok := claims["id"].(float64)
	if !ok {
		return nil, false
	}

	username, ok := claims["username"].(string)
	if !ok {
		return nil, false
	}

	return &models.JWTDto{ID: uint(id), Username: username}, true
}
