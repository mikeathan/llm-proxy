package weather

import (
	"math"
	"time"
)

// sunTimes works out sunrise and sunset at a place on a day, to a few minutes, for a service that gives neither. Both are nil where the sun does not rise or
// set that day. It is the usual sunrise equation: the sun's mean anomaly gives where it stands, and that and the latitude how long it is up.
func sunTimes(day time.Time, p Place) (rise, set *time.Time) {
	const (
		rad      = math.Pi / 180
		horizon  = -0.833 // degrees: the disc's radius and the bending of light at the horizon
		tilt     = 23.4397
		perigee  = 102.9372
		j2000Sec = 946728000 // 2000-01-01 12:00 UTC
	)
	noon := time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
	days := math.Round(float64(noon.Unix()-j2000Sec)/86400) - p.Longitude/360
	anomaly := math.Mod(357.5291+0.98560028*days, 360) * rad
	centre := 1.9148*math.Sin(anomaly) + 0.02*math.Sin(2*anomaly) + 0.0003*math.Sin(3*anomaly)
	along := math.Mod(anomaly/rad+centre+180+perigee, 360) * rad
	transit := days + 0.0053*math.Sin(anomaly) - 0.0069*math.Sin(2*along)
	declination := math.Asin(math.Sin(along) * math.Sin(tilt*rad))
	cosHour := (math.Sin(horizon*rad) - math.Sin(p.Latitude*rad)*math.Sin(declination)) / (math.Cos(p.Latitude*rad) * math.Cos(declination))
	if math.IsNaN(cosHour) || math.Abs(cosHour) > 1 {
		return nil, nil
	}
	half := math.Acos(cosHour) / (2 * math.Pi)
	at := func(d float64) *time.Time {
		t := time.Unix(j2000Sec+int64(d*86400), 0).UTC()
		return &t
	}
	return at(transit - half), at(transit + half)
}
