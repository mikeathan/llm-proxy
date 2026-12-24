package models

// PlacesConfig is the Places stack's settings (settings.yml → places:). Like RadioConfig it is not part of UserSettings, so saving the ordinary settings
// form cannot overwrite it. The owner's start point and saved places are the stack's own file, never settings.
type PlacesConfig struct {
	// Enabled is the module's switch. It is off until the owner opts in: using it tells a map server which part of the world is looked at.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled"`
	// CacheMB is what the map looked at lately may take on the disk, in megabytes; zero is the stack's own default. Areas the owner saved do not count.
	CacheMB int `yaml:"map_cache_mb,omitempty" json:"cache_mb,omitempty"`
	// LookupURL is another Nominatim server for what is known about a place (https); empty is OpenStreetMap's public one.
	LookupURL string `yaml:"place_lookup_url,omitempty" json:"lookup_url,omitempty"`
}
