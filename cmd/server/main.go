package main

// @title           imagor-style API
// @version         1.0
// @description     Image style management API.
// @host            localhost:8080
// @BasePath        /v1
// @securityDefinitions.apikey BearerAuth
// @in              header
// @name            Authorization

import (
	"flag"
	"log"

	"github.com/nekoimi/imagor-style/internal/app"
)

func main() {
	configPath := flag.String("config", "config/config.dev.yaml", "path to config file")
	flag.Parse()

	if err := app.Run(*configPath); err != nil {
		log.Fatalf("app stopped with error: %v", err)
	}
}
