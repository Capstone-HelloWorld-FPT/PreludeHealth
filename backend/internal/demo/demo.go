package demo

import (
	"log/slog"

	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

var parts = map[string]func(config.Config, *care.Ports){
	config.DemoCaregivers: func(cfg config.Config, ports *care.Ports) {
		ports.Caregivers = Caregivers{Ports: ports, Links: cfg.DemoCaregiverLinks}
	},
	config.DemoDaysOff:   func(_ config.Config, ports *care.Ports) { ports.DaysOff = DaysOff{} },
	config.DemoSuggester: func(_ config.Config, ports *care.Ports) { ports.Suggester = Suggester{} },
	config.DemoConsents: func(cfg config.Config, ports *care.Ports) {
		ports.Consents = Consents{
			Consents: ports.Consents, DecisionMakers: ports.DecisionMakers, EveryoneAgreedTo: cfg.DemoAgreedPurposes,
		}
	},
}

func Connect(cfg config.Config, ports *care.Ports) {
	if cfg.AppEnv != "local" {
		return
	}
	for _, name := range cfg.DemoParts {
		if connect, isKnown := parts[name]; isKnown {
			connect(cfg, ports)
			slog.Warn("a demo part with made-up data is connected", "part", name)
		}
	}
}
