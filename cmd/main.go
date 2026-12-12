package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"social-network-api/internal/config"
	"social-network-api/internal/models"

	"github.com/joho/godotenv"
)

func main() {
	portPtr := flag.Int("port", 5000, "Default port is 5000")

	flag.Parse()

	// .env is optional: in local dev it provides the variables, in production
	// (Render, Docker) they come from the environment itself.
	if err := godotenv.Load(); err == nil {
		log.Println("Loaded variables from .env")
	}

	configModel := getConfig()

	router := config.SetupApi(configModel)

	port := *portPtr
	if envPort, err := strconv.Atoi(os.Getenv("PORT")); err == nil {
		port = envPort
	}
	if err := router.Run(fmt.Sprintf(":%d", port)); err != nil {
		log.Fatal(err)
	}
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
		log.Fatal("SECRET_KEY environment variable is required")
	}
	if connectionStringConfig == "" && hostConfig == "" {
		log.Fatal("CONNECTION_STRING or DB_HOST environment variable is required")
	}

	var corsOriginsConfig []string
	for _, origin := range strings.Split(os.Getenv("CORS_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			corsOriginsConfig = append(corsOriginsConfig, origin)
		}
	}

	return models.Config{ConnectionString: connectionStringConfig, Database: models.Database{Host: hostConfig, Port: int(portConfig), User: userConfig, DBName: dbNameConfig, Password: passwordConfig}, SecretKey: secretKeyConfig, CorsOrigins: corsOriginsConfig, CloudinaryURL: os.Getenv("CLOUDINARY_URL")}
}
