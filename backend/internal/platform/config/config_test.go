package config

import (
	"strings"
	"testing"
)

func TestDemoPartsOnlyRunOnADevelopersComputer(t *testing.T) {
	valid := Config{JWTSecret: strings.Repeat("s", 32), AppEnv: "local", DemoParts: []string{DemoDaysOff, DemoConsents, DemoCaregivers}}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}

	for _, env := range []string{"production", "Production", "staging", "Local", ""} {
		cfg := valid
		cfg.AppEnv = env
		if cfg.Validate() == nil {
			t.Errorf("APP_ENV=%q started with a demo part", env)
		}
	}

	unknown := valid
	unknown.DemoParts = []string{DemoDaysOff, "no_such_part"}
	if unknown.Validate() == nil {
		t.Error("an unknown demo part started")
	}
}
