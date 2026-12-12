package services

import (
	"errors"
	"net/http"
	"regexp"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"social-network-api/internal/models"
	"social-network-api/internal/pkg"
)

func isEmailValid(e string) bool {
	emailRegex := regexp.MustCompile("^[a-zA-Z0-9.!#$%&'*+/=?^_`{|}~-]+@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$")
	return emailRegex.MatchString(e)
}

// Hash (same cost as HashPassword) of a random value nobody knows, compared in
// Login when the user does not exist.
const dummyPasswordHash = "$2a$14$vZqUWIT77GVc9OLnqqETiOLgBEexuYRF0RKHmaDhru4.9CIAsSK.S"

func HashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), 14) // El segundo parámetro es el costo, ajustable según necesidades
	return string(bytes), err
}

func CheckPasswordHash(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func profileToResponseAuth(profile *models.Profile, username string) *models.ProfileResponse {
	return &models.ProfileResponse{
		ID:             profile.ID,
		Name:           profile.Name,
		RichText:       profile.RichText,
		Follow:         false,
		Username:       username,
		ProfilePhotoID: profile.ProfilePhotoID,
		BannerPhotoID:  profile.BannerPhotoID,
	}
}

type AuthService struct {
	db         *gorm.DB
	jwtService *JWTService
}

func NewAuthService(db *gorm.DB, jwtService *JWTService) *AuthService {
	return &AuthService{db: db, jwtService: jwtService}
}

func (s *AuthService) Register(request *models.RegisterRequest) *pkg.ApiResponse[models.LoginResponse] {
	if len(request.Password) < 8 {
		return pkg.NewApiResponse[models.LoginResponse](http.StatusBadRequest, "Password must be at least 8 characters", nil)
	}

	if !isEmailValid(request.Email) {
		return pkg.NewApiResponse[models.LoginResponse](http.StatusBadRequest, "Invalid email", nil)
	}

	// Checked before hashing, which takes about a second
	if err := checkAvailable(s.db, "username", request.Username, "Username already exists"); err != nil {
		return errorResponse[models.LoginResponse](err)
	}
	if err := checkAvailable(s.db, "email", request.Email, "Email already exists"); err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	hashedPassword, err := HashPassword(request.Password)
	if err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	user := models.User{Username: request.Username, Email: request.Email, Password: hashedPassword}
	profile := models.Profile{Name: request.Name}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		// The unique indexes catch a concurrent registration of the same user
		if err := tx.Create(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return conflict("Username or email already exists")
			}
			return err
		}

		profile.UserID = user.ID
		return tx.Create(&profile).Error
	})
	if err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	return s.loginResponse(&profile, user.Username)
}

func checkAvailable(tx *gorm.DB, column string, value string, message string) error {
	err := tx.Where(column+" = ?", value).First(&models.User{}).Error
	if err == nil {
		return conflict(message)
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	return err
}

func (s *AuthService) Login(request *models.LoginRequest) *pkg.ApiResponse[models.LoginResponse] {
	var user models.User
	err := s.db.Where("username = ? OR email = ?", request.Username, request.Username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		// Compare anyway so an unknown user takes as long as a wrong password
		CheckPasswordHash(request.Password, dummyPasswordHash)
		return pkg.NewApiResponse[models.LoginResponse](http.StatusUnauthorized, "Incorrect user or password", nil)
	}
	if err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	if !CheckPasswordHash(request.Password, user.Password) {
		return pkg.NewApiResponse[models.LoginResponse](http.StatusUnauthorized, "Incorrect user or password", nil)
	}

	var profile models.Profile
	if err := s.db.Where("user_id = ?", user.ID).First(&profile).Error; err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	return s.loginResponse(&profile, user.Username)
}

func (s *AuthService) Renew(request *models.JWTDto) *pkg.ApiResponse[models.LoginResponse] {
	profile := models.Profile{}
	err := s.db.Preload("User").First(&profile, request.ID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return pkg.NewApiResponse[models.LoginResponse](http.StatusUnauthorized, "Invalid token", nil)
	}
	if err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	return s.loginResponse(&profile, profile.User.Username)
}

func (s *AuthService) loginResponse(profile *models.Profile, username string) *pkg.ApiResponse[models.LoginResponse] {
	token, err := s.jwtService.GenerateJWT(profile.ID, username)
	if err != nil {
		return errorResponse[models.LoginResponse](err)
	}

	return pkg.NewOk(&models.LoginResponse{Username: username, Token: token, Profile: *profileToResponseAuth(profile, username)})
}
