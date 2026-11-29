package app

import (
	"context"
	"errors"
	"net/http"

	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/core/weather"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// weatherOpener is the guarded client the weather service asks through (CONSTITUTION I.2): a plain request goes through OpenWith; one that carries a key (in
// the address or in a header) goes through OpenCredentialed, which keeps the key out of every log and error and does not follow a redirect. A status that is
// not 200 comes back as a weather.StatusError so the provider can tell a refused key from a broken service.
type weatherOpener struct{ net *tools.NetworkTools }

func (o weatherOpener) Open(ctx context.Context, r weather.Request) (*http.Response, error) {
	accept := r.Header["Accept"]
	headers := map[string]string{}
	credentialed := len(r.Secret) > 0
	for name, v := range r.Header {
		if name != "Accept" {
			headers[name] = v
			credentialed = true
		}
	}
	var resp *http.Response
	var err error
	if credentialed {
		resp, err = o.net.OpenCredentialed(ctx, r.URL, r.Secret, accept, headers)
	} else {
		resp, err = o.net.OpenWith(ctx, r.URL, accept, nil)
	}
	var se *tools.StatusError
	if errors.As(err, &se) {
		return nil, &weather.StatusError{Code: se.Code}
	}
	return resp, err
}

// wireWeather builds the one weather service (ADR-0092). It reads the service and the place from the registry and the key from the secrets on each
// read, so a change in Settings takes effect on the next one; it runs no loop of its own.
func (s *AppServices) wireWeather(dataMgr *storage.DataManager) {
	guard := func(context.Context) models.NetworkGuardrailsConfig {
		return dataMgr.Settings().Get().Guardrails.Network
	}
	s.weather = weather.NewService(weather.Source{
		Opener: weatherOpener{net: tools.NewNetworkTools(guard, s.logger)},
		Settings: func() weather.Settings {
			w := s.AppCtx.GetRegistry().Weather
			set := weather.Settings{Provider: weather.ID(w.Provider)}
			if w.Place != nil {
				set.Place = weather.Place{Name: w.Place.Name, Latitude: w.Place.Latitude, Longitude: w.Place.Longitude}
			}
			return set
		},
		Key: func(id weather.ID) string {
			return s.AppCtx.Secrets().GetSecret(models.SecretCategoryWeather, string(id))
		},
	})
}
