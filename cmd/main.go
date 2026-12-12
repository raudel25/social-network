package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"social-network-api/internal/config"
	"social-network-api/internal/models"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	portPtr := flag.Int("port", 5000, "Default port is 5000")

	flag.Parse()

	// .env is optional: in local dev it provides the variables, in production
	// (Render, Docker) they come from the environment itself.
	loadedEnv := godotenv.Load() == nil

	setupLogger(os.Getenv("LOG_FORMAT"))
	if loadedEnv {
		slog.Info("loaded variables from .env")
	}

	configModel := getConfig()

	router, err := config.SetupApi(configModel)
	if err != nil {
		fatal(err.Error())
	}

	port := *portPtr
	if envPort, err := strconv.Atoi(os.Getenv("PORT")); err == nil {
		port = envPort
	}
	slog.Info("listening", "port", port)
	if err := router.Run(fmt.Sprintf(":%d", port)); err != nil {
		fatal(err.Error())
	}
}

// setupLogger logs JSON, one object per line, unless format is "text"
// (easier to read locally).
func setupLogger(format string) {
	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, nil)
	if format == "text" {
		handler = slog.NewTextHandler(os.Stdout, nil)
	}
	slog.SetDefault(slog.New(handler))
	gin.SetMode(gin.ReleaseMode)
}

func fatal(message string) {
	slog.Error(message)
	os.Exit(1)
}

func getConfig() models.Config {
	hostConfig := os.Getenv("DB_HOST")
	portConfig, _ := strconv.ParseInt(os.Getenv("DB_PORT"), 10, 32)
	dbNameConfig := os.Getenv("DB_NAME")
	userConfig := os.Getenv("DB_USER")
	passwordConfig := os.Getenv("DB_PASSWORD")
	secretKeyConfig := os.Getenv("SECRET_KEY")
	connectionStringConfig := os.Getenv("CONNECTION_STRING")

	if secretKeyConfig == "" {
		fatal("SECRET_KEY environment variable is required")
	}
	if connectionStringConfig == "" && hostConfig == "" {
		fatal("CONNECTION_STRING or DB_HOST environment variable is required")
	}

	var corsOriginsConfig []string
	for _, origin := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			corsOriginsConfig = append(corsOriginsConfig, origin)
		}
	}

	return models.Config{ConnectionString: connectionStringConfig, Database: models.Database{Host: hostConfig, Port: int(portConfig), User: userConfig, DBName: dbNameConfig, Password: passwordConfig}, SecretKey: secretKeyConfig, CorsOrigins: corsOriginsConfig, CloudinaryURL: os.Getenv("CLOUDINARY_URL")}
}
