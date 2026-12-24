package storage

import "llm-proxy/models"

// placesView projects AppConfig.Places: the Places stack's switch. It is a view of its own, not part of UserSettings, so the
// ordinary settings save never touches it.
type placesView struct {
	mgr *DataManager
}

// Get returns a copy of the Places settings; an absent section is the zero value, in which the module is off.
func (v *placesView) Get() models.PlacesConfig {
	return GetProjected(v.mgr.appConfigStore, func(cfg *models.AppConfig) models.PlacesConfig {
		if cfg.Places == nil {
			return models.PlacesConfig{}
		}
		return *cfg.Places
	})
}

// Update applies fn to a copy of the settings and saves the result.
func (v *placesView) Update(fn func(*models.PlacesConfig) error) error {
	return v.mgr.appConfigStore.Update(func(cfg *models.AppConfig) error {
		var next models.PlacesConfig
		if cfg.Places != nil {
			next = *cfg.Places
		}
		if err := fn(&next); err != nil {
			return err
		}
		cfg.Places = &next
		return nil
	})
}
