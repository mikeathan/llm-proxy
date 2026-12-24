package brief

import (
	"context"
	"errors"

	"llm-proxy-stacks/sdk"
)

// WeatherHours is how many of the coming hours an edition keeps: the half day it draws, from the morning into the dark or from the evening to the next morning.
const WeatherHours = stacksdk.MaxWeatherHours

// WeatherBlock is the weather part of an issue, as the core's Weather port gave it (ADR-0092): a forecast (View), or Unavailable when the weather is set up
// but could not be read this time. It is never drawn as fine weather. Weather that is not set up makes no block at all.
type WeatherBlock struct {
	Unavailable bool                  `json:"unavailable,omitempty"`
	View        *stacksdk.WeatherView `json:"view,omitempty"`
}

// weatherBlock reads the Weather port for the edition. Nothing set up is no block (the owner has not asked for weather anywhere, and the brief says nothing);
// any other failure, a bad key, a service that is down or a forecast that has run out, is a block that says so. It never fails the edition. The forecast is
// bounded to WeatherHours and goes nowhere but the stored issue: it is not a model prompt, and the Telegram summary does not carry it.
func weatherBlock(ctx context.Context, read func(ctx context.Context, n int) (stacksdk.WeatherView, error)) *WeatherBlock {
	view, err := read(ctx, WeatherHours)
	var se *stacksdk.Error
	switch {
	case errors.As(err, &se) && se.Code == stacksdk.CodeUnavailable && se.Message == stacksdk.WeatherNotSetUp:
		return nil
	case err != nil || len(view.Hours) == 0:
		return &WeatherBlock{Unavailable: true}
	}
	view.Hours = view.Hours[:min(len(view.Hours), WeatherHours)]
	return &WeatherBlock{View: &view}
}
