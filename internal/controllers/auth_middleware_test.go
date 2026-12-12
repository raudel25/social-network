package controllers

import (
	"net/http"
	"net/http/httptest"
	"social-network-api/internal/services"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func authRequest(jwtService *services.JWTService, header string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/me", AuthMiddleware(jwtService), func(c *gin.Context) {
		c.String(http.StatusOK, GetJWT(c).Username)
	})

	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	return w
}

func TestAuthMiddleware(t *testing.T) {
	jwtService := services.NewJwtService("test-secret")
	token, err := jwtService.GenerateJWT(7, "alice")
	if err != nil {
		t.Fatal(err)
	}

	otherService := services.NewJwtService("other-secret")
	foreignToken, _ := otherService.GenerateJWT(7, "alice")

	// Valid signature, but the claims do not have the expected types
	malformed, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"id":       "7",
		"username": 42,
		"exp":      time.Now().Add(time.Hour).Unix(),
	}).SignedString([]byte("test-secret"))

	tests := []struct {
		name   string
		header string
		status int
	}{
		{"bare token", token, http.StatusOK},
		{"bearer token", "Bearer " + token, http.StatusOK},
		{"no header", "", http.StatusUnauthorized},
		{"garbage", "Bearer not-a-token", http.StatusUnauthorized},
		{"other secret", foreignToken, http.StatusUnauthorized},
		{"malformed claims", malformed, http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := authRequest(jwtService, tt.header)
			if w.Code != tt.status {
				t.Fatalf("expected %d, got %d: %s", tt.status, w.Code, w.Body.String())
			}
			if tt.status == http.StatusOK && w.Body.String() != "alice" {
				t.Fatalf("expected alice, got %s", w.Body.String())
			}
		})
	}
}
