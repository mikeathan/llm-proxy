package brief

import (
	"context"
	"errors"

	"llm-proxy-stacks/sdk"
)

// WeatherHours is how many of the coming hours an edition keeps: enough for the morning or the evening ahead, few enough to read at a glance.
const WeatherHours = 6

// WeatherBlock is the weather part of an issue, as the core's Weather port gave it (ADR-0092). It says which of three things happened, because they are not
// the same: a forecast (View), nothing set up yet (NotSetUp, with a way to fix it on the screen), or a service that could not be read (Unavailable). Neither
// of the last two is ever drawn as fine weather.
type WeatherBlock struct {
	NotSetUp    bool                  `json:"not_set_up,omitempty"`
	Unavailable bool                  `json:"unavailable,omitempty"`
	View        *stacksdk.WeatherView `json:"view,omitempty"`
}

// weatherBlock reads the Weather port for the edition. A port that fails is a block that says so; it never fails the edition. The forecast is bounded to
// WeatherHours and goes nowhere but the stored issue: it is not a model prompt, and the Telegram summary does not carry it.
func weatherBlock(ctx context.Context, read func(ctx context.Context, n int) (stacksdk.WeatherView, error)) *WeatherBlock {
	view, err := read(ctx, WeatherHours)
	var se *stacksdk.Error
	switch {
	case errors.As(err, &se) && se.Code == stacksdk.CodeUnavailable && se.Message == stacksdk.WeatherNotSetUp:
		return &WeatherBlock{NotSetUp: true}
	case err != nil || len(view.Hours) == 0:
		return &WeatherBlock{Unavailable: true}
	}
	view.Hours = view.Hours[:min(len(view.Hours), WeatherHours)]
	return &WeatherBlock{View: &view}
}
