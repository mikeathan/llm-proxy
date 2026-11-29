package weather

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"
)

// What the service keeps: a read is reused for cacheFor, and when a refresh fails the last good forecast is still served, marked stale, for up to staleFor.
const (
	cacheFor     = 30 * time.Minute
	staleFor     = 12 * time.Hour
	fetchTimeout = 20 * time.Second
)

// ErrNotSetUp and ErrNoKey are the two states before a forecast can be asked for: no place or provider chosen, and a service that needs a key that has not been given.
var (
	ErrNotSetUp = errors.New("weather is not set up")
	ErrNoKey    = errors.New("weather needs a key")
)

// Settings is what the owner chose: a service and a place (coordinates already rounded; see models.WeatherConfig).
type Settings struct {
	Provider ID
	Place    Place
}

// Source is everything the service reads from the app, so it holds no configuration of its own and a change takes effect on the next read.
type Source struct {
	Settings func() Settings
	// Key returns the stored key for a service, empty when none.
	Key    func(ID) string
	Opener Opener
	Now    func() time.Time
}

// Result is a forecast with how fresh it is. Stale means a refresh failed and this is the last good one (Problem says why); Age is how old it is.
type Result struct {
	Forecast Forecast
	Stale    bool
	Age      time.Duration
	Problem  string
}

// Service is the one weather reader the whole app asks (ADR-0092): the Newsroom, a card, a tool. It reads on demand with a small cache and never
// runs a loop of its own.
type Service struct {
	src      Source
	geocoder Geocoder
	mu       sync.Mutex
	entry    *entry
}

type entry struct {
	key  string
	at   time.Time
	data Forecast
}

// NewService makes the service. The geocoder is always Open-Meteo's, whichever forecast service is chosen.
func NewService(src Source) *Service {
	if src.Now == nil {
		src.Now = time.Now
	}
	return &Service{src: src, geocoder: &OpenMeteo{Opener: src.Opener}}
}

// Search finds places for what the owner typed. The text goes to Open-Meteo's geocoder and nowhere else.
func (s *Service) Search(ctx context.Context, text string) ([]Place, error) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	return s.geocoder.Search(ctx, text)
}

// Forecast returns the forecast for the saved place. fresh skips the cache (the Settings test button); otherwise a read younger than cacheFor is reused.
// A failed refresh returns the last good forecast marked stale; a refused key is always an error, because waiting does not help.
func (s *Service) Forecast(ctx context.Context, fresh bool) (Result, error) {
	set := s.src.Settings()
	spec, ok := Lookup(set.Provider)
	if !ok || !set.Place.Valid() {
		return Result{}, ErrNotSetUp
	}
	key := ""
	if spec.RequiresKey {
		if key = s.src.Key(spec.ID); key == "" {
			return Result{}, ErrNoKey
		}
	}
	place := set.Place.Rounded()
	ck := string(spec.ID) + "|" + strconv.FormatFloat(place.Latitude, 'f', 1, 64) + "|" + strconv.FormatFloat(place.Longitude, 'f', 1, 64)
	now := s.src.Now()
	if cached, ok := s.cached(ck); ok && !fresh && now.Sub(cached.at) < cacheFor {
		return Result{Forecast: cached.data, Age: now.Sub(cached.at)}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	got, err := spec.New(s.src.Opener, key).Forecast(ctx, place)
	if err == nil {
		s.mu.Lock()
		s.entry = &entry{key: ck, at: now, data: got}
		s.mu.Unlock()
		return Result{Forecast: got}, nil
	}
	if cached, ok := s.cached(ck); ok && !errors.Is(err, ErrCredential) && now.Sub(cached.at) <= staleFor {
		return Result{Forecast: cached.data, Stale: true, Age: now.Sub(cached.at), Problem: err.Error()}, nil
	}
	return Result{}, err
}

// State says where the setup stands, without any network: ready, no place or service chosen, or a key still to give.
func (s *Service) State() error {
	set := s.src.Settings()
	spec, ok := Lookup(set.Provider)
	if !ok || !set.Place.Valid() {
		return ErrNotSetUp
	}
	if spec.RequiresKey && s.src.Key(spec.ID) == "" {
		return ErrNoKey
	}
	return nil
}

func (s *Service) cached(key string) (entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entry == nil || s.entry.key != key {
		return entry{}, false
	}
	return *s.entry, true
}
