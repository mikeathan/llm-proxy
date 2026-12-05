package app

import (
	"time"

	"llm-proxy/internal/core/tools/weathertool"
)

// initWeatherTool gives the assistant the weather tool: the saved place's forecast, read through the one weather service on the call and never on a
// poll. It needs wireWeather to have run.
func (c *Container) initWeatherTool(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if registry == nil || s.weather == nil {
		return
	}
	registry.Use(weathertool.Module(s.weather, time.Now))
}
