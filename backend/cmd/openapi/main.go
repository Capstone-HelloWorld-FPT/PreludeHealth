package main

import (
	"encoding/json"
	"fmt"
	"os"

	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/platform/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	_, humaAPI := api.New(cfg, nil, nil, api.NewClinic(cfg, nil))
	out, err := json.MarshalIndent(humaAPI.OpenAPI(), "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal openapi: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
