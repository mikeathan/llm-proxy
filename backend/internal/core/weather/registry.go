package weather

// ID names a forecast service. The values are the wire and storage strings (models.WeatherProvider), and a test keeps the two lists equal.
type ID string

// The forecast services, in the order the Settings list shows them.
const (
	OpenMeteoID  ID = "open_meteo"
	WeatherAPIID ID = "weatherapi"
	MetOfficeID  ID = "met_office"
)

// Spec is one forecast service: how the Settings list describes it and how to make it. Adding a service is one constructor file and one row here,
// never a self-registration (engineering-practices "No init()").
type Spec struct {
	ID    ID
	Label string
	// Region is where it can give a forecast; empty means everywhere.
	Region string
	// RequiresKey says the owner has to supply a key (a token from the service's own site).
	RequiresKey bool
	// KeyHelp is where the owner gets one.
	KeyHelp string
	New     func(o Opener, key string) Forecaster
}

var specs = []Spec{
	{ID: OpenMeteoID, Label: "Open-Meteo", KeyHelp: "", New: func(o Opener, _ string) Forecaster { return &OpenMeteo{Opener: o} }},
	{ID: WeatherAPIID, Label: "WeatherAPI.com", RequiresKey: true, KeyHelp: "weatherapi.com: sign up for a free key",
		New: func(o Opener, key string) Forecaster { return &WeatherAPI{Opener: o, Key: key} }},
	{ID: MetOfficeID, Label: "Met Office", Region: "UK only", RequiresKey: true, KeyHelp: "datahub.metoffice.gov.uk: subscribe to Site Specific for a key",
		New: func(o Opener, key string) Forecaster { return &MetOffice{Opener: o, Key: key} }},
}

// Specs returns the forecast services in display order.
func Specs() []Spec { return append([]Spec(nil), specs...) }

// Lookup returns the spec for an id.
func Lookup(id ID) (Spec, bool) {
	for _, s := range specs {
		if s.ID == id {
			return s, true
		}
	}
	return Spec{}, false
}
