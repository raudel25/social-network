package config

import (
	"log"
	"os"
	"social-network-api/internal/controllers"
	"social-network-api/internal/db"
	"social-network-api/internal/models"
	"social-network-api/internal/services"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func SetupApi(config models.Config) *gin.Engine {
	r := gin.Default()

	corsConfig := cors.Config{
		AllowMethods:  []string{"GET", "POST", "PUT", "DELETE"},
		AllowHeaders:  []string{"Authorization", "Content-Type"},
		ExposeHeaders: []string{"Content-Length"},
		MaxAge:        12 * time.Hour,
	}
	if len(config.CorsOrigins) == 0 {
		log.Println("CORS_ORIGINS is not set: allowing every origin")
		corsConfig.AllowAllOrigins = true
	} else {
		corsConfig.AllowOrigins = config.CorsOrigins
	}
	r.Use(cors.New(corsConfig))

	db := db.ConnectDatabase(config)

	jwtService := services.NewJwtService(config.SecretKey)
	authService := services.NewAuthService(db, jwtService)
	postService := services.NewPostService(db)
	profileService := services.NewProfileService(db)
	photoService := services.NewPhotoService(db)

	authRoutes(r, authService, jwtService)
	postRoutes(r, postService, jwtService)
	profileRoutes(r, profileService, jwtService)
	photoRoutes(r, photoService, jwtService)

	if err := os.MkdirAll("uploads", os.ModePerm); err != nil {
		panic("Error creating uploads directory: " + err.Error())
	}

	return r
}

func authRoutes(r *gin.Engine, authService *services.AuthService, jwtService *services.JWTService) {
	controller := controllers.NewUserController(authService)
	auth := r.Group("/auth")

	auth.POST("/login", controller.Login)
	auth.POST("/register", controller.Register)
	auth.POST("/renew", controllers.AuthMiddleware(jwtService), controller.Renew)
}

func postRoutes(r *gin.Engine, postService *services.PostService, jwtService *services.JWTService) {
	controller := controllers.NewPostController(postService)
	post := r.Group("/post", controllers.AuthMiddleware(jwtService))

	post.POST("", controller.NewPost)
	post.GET("", controller.GetPost)
	post.GET("/:id", controller.GetPostByID)
	post.GET("/rePost/:id", controller.GetPostsByRePostID)
	post.GET("/user/:username", controller.GetPostsByUser)
	post.POST("/message/:id", controller.MessagePost)
	post.POST("/reaction/:id", controller.ReactionPost)
}

func profileRoutes(r *gin.Engine, profileService *services.ProfileService, jwtService *services.JWTService) {
	controller := controllers.NewProfileController(profileService)
	post := r.Group("/profile", controllers.AuthMiddleware(jwtService))

	post.GET("", controller.GetProfiles)
	post.GET("/search", controller.GetSearch)
	post.GET("/user/:username", controller.GetByUsername)
	post.GET("/followed/:username", controller.GetByFollowed)
	post.GET("/reactions/:id", controller.GetReactionsPost)
	post.GET("/follower/:username", controller.GetByFollower)
	post.PUT("", controller.EditProfile)
	post.POST("/followUnFollow/:id", controller.FollowUnFollow)
}

func photoRoutes(r *gin.Engine, photoService *services.PhotoService, jwtService *services.JWTService) {
	controller := controllers.NewPhotoController(photoService)
	photo := r.Group("/photo")

	photo.GET("/:id", controller.GetPhoto)
	photo.POST("/upload", controllers.AuthMiddleware(jwtService), controller.UploadPhoto)
}
