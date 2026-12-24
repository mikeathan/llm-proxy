package models

// PlacesConfig is the Places stack's settings (settings.yml → places:). Like RadioConfig it is not part of UserSettings, so saving the ordinary settings
// form cannot overwrite it. The owner's start point and saved places are the stack's own file, never settings.
type PlacesConfig struct {
	// Enabled is the module's switch. It is off until the owner opts in: using it tells a map server which part of the world is looked at.
	Enabled bool `yaml:"enabled,omitempty" json:"enabled"`
}
