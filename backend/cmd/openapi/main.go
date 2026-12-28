package main

import (
	"encoding/json"
	"fmt"
	"os"

	"preludehealth/backend/internal"
	"preludehealth/backend/internal/platform/config"
)

func main() {
	_, api := internal.NewApp(config.Load(), nil, nil)
	out, err := json.MarshalIndent(api.OpenAPI(), "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "marshal openapi: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
