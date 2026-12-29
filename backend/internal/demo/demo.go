package demo

import (
	"log/slog"

	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

var parts = map[string]func(*care.Ports){
	config.DemoDaysOff: func(ports *care.Ports) { ports.DaysOff = DaysOff{} },
}

func Connect(cfg config.Config, ports *care.Ports) {
	if cfg.AppEnv != "local" {
		return
	}
	for _, name := range cfg.DemoParts {
		if connect, isKnown := parts[name]; isKnown {
			connect(ports)
			slog.Warn("a demo part with made-up data is connected", "part", name)
		}
	}
}
