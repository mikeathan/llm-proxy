package places

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Opening hours are written in OpenStreetMap's own short language ("Mo-Fr 09:00-17:00; Sa 10:00-14:00; PH off"). The common part of it is read here. What is
// not understood gives no answer at all: "closed" said of a place that is open is worse than nothing.

const (
	minutesPerDay = 24 * 60
	// lookAhead is how many days are searched for the next change.
	lookAhead = 8
)

var weekdays = map[string]int{"Su": 0, "Mo": 1, "Tu": 2, "We": 3, "Th": 4, "Fr": 5, "Sa": 6}

var months = map[string]int{"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "May": 5, "Jun": 6, "Jul": 7, "Aug": 8, "Sep": 9, "Oct": 10, "Nov": 11, "Dec": 12}

// span is a time of a day in minutes; to is past midnight when it is over minutesPerDay.
type span struct{ from, to int }

// hoursRule is one part of the hours: the days it speaks of, and when the place is open on them (never, when spans is empty).
type hoursRule struct {
	// dates are inclusive ranges of month*100+day; none means the whole year.
	dates [][2]int
	// days are the weekdays; none means all.
	days  []int
	spans []span
}

type openingHours []hoursRule

var (
	// newDays finds a list that goes on with other days after a time ("Mo-Fr 09:00-17:00, Sa 10:00-14:00"), which means the same as a semicolon.
	newDays   = regexp.MustCompile(`(\d{2}:\d{2}|off|closed)\s*,\s*((?:Mo|Tu|We|Th|Fr|Sa|Su|PH)\b)`)
	dateRange = regexp.MustCompile(`^(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec)(?: (\d{1,2}))?(?:-(?:(Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) ?)?(\d{1,2})?)?$`)
	timeRange = regexp.MustCompile(`^(\d{1,2}):(\d{2})\s*-\s*(\d{1,2}):(\d{2})$`)
	dayPart   = regexp.MustCompile(`^(Mo|Tu|We|Th|Fr|Sa|Su|PH)(?:-(Mo|Tu|We|Th|Fr|Sa|Su))?$`)
	spaces    = regexp.MustCompile(`\s+`)
	aroundSep = regexp.MustCompile(`\s*([,-])\s*`)
)

// parseHours reads hours; ok is false when any part of them is not understood.
func parseHours(text string) (rules openingHours, ok bool) {
	text = newDays.ReplaceAllString(spaces.ReplaceAllString(strings.TrimSpace(text), " "), "$1; $2")
	for _, part := range strings.Split(text, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		rule, use, ok := parseRule(part)
		if !ok {
			return nil, false
		}
		if use {
			rules = append(rules, rule)
		}
	}
	return rules, len(rules) > 0
}

// parseRule reads one part. use is false for one about public holidays alone, which this program does not know the dates of.
func parseRule(part string) (r hoursRule, use, ok bool) {
	if part == "24/7" {
		return hoursRule{spans: []span{{0, minutesPerDay}}}, true, true
	}
	part = aroundSep.ReplaceAllString(part, "$1")
	words := strings.Split(part, " ")
	last := words[len(words)-1]
	if r.spans, ok = parseSpans(last); !ok {
		return r, false, false
	}
	picks := strings.TrimSuffix(strings.Join(words[:len(words)-1], " "), ":")
	if picks == "" {
		return r, true, true
	}
	dates, days := splitPicks(picks)
	if r.dates, ok = parseDates(dates); !ok {
		return r, false, false
	}
	var holidays bool
	if r.days, holidays, ok = parseDays(days); !ok {
		return r, false, false
	}
	return r, !(holidays && len(r.days) == 0), true
}

// splitPicks parts "Jun 21-Sep 02 Mo-Fr" into its dates and its days.
func splitPicks(s string) (dates, days string) {
	at := strings.LastIndex(s, " ")
	last := strings.TrimSuffix(s[at+1:], ":")
	first, _, _ := strings.Cut(last, ",")
	if dayPart.MatchString(first) {
		return strings.TrimSuffix(strings.TrimSpace(s[:at+1]), ":"), last
	}
	return s, ""
}

func parseSpans(s string) ([]span, bool) {
	if s == "off" || s == "closed" {
		return nil, true
	}
	var out []span
	for _, part := range strings.Split(s, ",") {
		m := timeRange.FindStringSubmatch(part)
		if m == nil {
			return nil, false
		}
		from, to := number(m[1])*60+number(m[2]), number(m[3])*60+number(m[4])
		if to <= from {
			to += minutesPerDay
		}
		if from >= minutesPerDay || to > 2*minutesPerDay {
			return nil, false
		}
		out = append(out, span{from, to})
	}
	return out, true
}

func parseDays(s string) (days []int, holidays, ok bool) {
	if s == "" {
		return nil, false, true
	}
	for _, part := range strings.Split(s, ",") {
		m := dayPart.FindStringSubmatch(part)
		if m == nil {
			return nil, false, false
		}
		if m[1] == "PH" {
			holidays = true
			continue
		}
		first := weekdays[m[1]]
		last := first
		if m[2] != "" {
			last = weekdays[m[2]]
		}
		for d := first; ; d = (d + 1) % 7 {
			days = append(days, d)
			if d == last {
				break
			}
		}
	}
	return days, holidays, true
}

func parseDates(s string) ([][2]int, bool) {
	if s == "" {
		return nil, true
	}
	var out [][2]int
	for _, part := range strings.Split(s, ",") {
		m := dateRange.FindStringSubmatch(part)
		if m == nil {
			return nil, false
		}
		out = append(out, datesOf(m))
	}
	return out, true
}

// datesOf turns "Jun 21-Sep 02", "Jun-Sep", "Dec 24-26" or "Dec 25" into its first and last day.
func datesOf(m []string) [2]int {
	first, last := months[m[1]], months[m[1]]
	if m[3] != "" {
		last = months[m[3]]
	}
	from, to := 1, 31
	if m[2] != "" {
		from = number(m[2])
		if m[3] == "" {
			to = from
		}
	}
	if m[4] != "" {
		to = number(m[4])
	}
	return [2]int{first*100 + from, last*100 + to}
}

func number(s string) int { n, _ := strconv.Atoi(s); return n }

func (r hoursRule) speaksOf(day time.Time) bool {
	if len(r.days) > 0 && !slices.Contains(r.days, int(day.Weekday())) {
		return false
	}
	if len(r.dates) == 0 {
		return true
	}
	at := int(day.Month())*100 + day.Day()
	return slices.ContainsFunc(r.dates, func(d [2]int) bool {
		if d[0] <= d[1] {
			return at >= d[0] && at <= d[1]
		}
		return at >= d[0] || at <= d[1] // over New Year
	})
}

// on gives the times of one day: the last rule that speaks of it wins.
func (h openingHours) on(day time.Time) []span {
	for _, r := range slices.Backward(h) {
		if r.speaksOf(day) {
			return r.spans
		}
	}
	return nil
}

// OpenNow is whether a place is open by its published hours, and when that changes ("" when not within a week).
type OpenNow struct {
	Open bool `json:"open"`
	// Until is the local time of the next change, as "17:00" or "Mon 09:00".
	Until string `json:"until,omitempty"`
}

// at says whether the place is open at a local time.
func (h openingHours) at(now time.Time) OpenNow {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	minute := now.Hour()*60 + now.Minute()
	spans := h.week(midnight)
	open := slices.IndexFunc(spans, func(s span) bool { return minute >= s.from && minute < s.to })
	if open < 0 {
		next := slices.IndexFunc(spans, func(s span) bool { return s.from > minute })
		if next < 0 {
			return OpenNow{}
		}
		return OpenNow{Until: clockWords(midnight, spans[next].from)}
	}
	if spans[open].to >= (lookAhead-1)*minutesPerDay {
		return OpenNow{Open: true} // day and night
	}
	return OpenNow{Open: true, Until: clockWords(midnight, spans[open].to)}
}

// week lists the opening times from yesterday on in minutes since midnight, joined where one runs into the next.
func (h openingHours) week(midnight time.Time) (out []span) {
	for d := -1; d < lookAhead; d++ {
		day := slices.Clone(h.on(midnight.AddDate(0, 0, d)))
		slices.SortFunc(day, func(a, b span) int { return a.from - b.from })
		for _, s := range day {
			s.from, s.to = s.from+d*minutesPerDay, s.to+d*minutesPerDay
			if n := len(out); n > 0 && s.from <= out[n-1].to {
				out[n-1].to = max(out[n-1].to, s.to)
				continue
			}
			out = append(out, s)
		}
	}
	return out
}

func clockWords(midnight time.Time, minute int) string {
	at := time.Date(midnight.Year(), midnight.Month(), midnight.Day(), 0, minute, 0, 0, midnight.Location())
	if minute <= minutesPerDay {
		return at.Format("15:04")
	}
	return at.Format("Mon 15:04")
}

// countryZones are the countries with one time zone. For the others, such as the United States, a place's own time is known only near the owner.
var countryZones = map[string]string{
	"ad": "Europe/Andorra", "ae": "Asia/Dubai", "al": "Europe/Tirane", "at": "Europe/Vienna", "ba": "Europe/Sarajevo", "be": "Europe/Brussels", "bg": "Europe/Sofia",
	"ch": "Europe/Zurich", "co": "America/Bogota", "cr": "America/Costa_Rica", "cy": "Asia/Nicosia", "cz": "Europe/Prague", "de": "Europe/Berlin", "dk": "Europe/Copenhagen",
	"ee": "Europe/Tallinn", "eg": "Africa/Cairo", "fi": "Europe/Helsinki", "fr": "Europe/Paris", "gb": "Europe/London", "gg": "Europe/Guernsey", "gr": "Europe/Athens",
	"hk": "Asia/Hong_Kong", "hr": "Europe/Zagreb", "hu": "Europe/Budapest", "ie": "Europe/Dublin", "il": "Asia/Jerusalem", "im": "Europe/Isle_of_Man", "in": "Asia/Kolkata",
	"is": "Atlantic/Reykjavik", "it": "Europe/Rome", "je": "Europe/Jersey", "jp": "Asia/Tokyo", "ke": "Africa/Nairobi", "kr": "Asia/Seoul", "li": "Europe/Vaduz",
	"lk": "Asia/Colombo", "lt": "Europe/Vilnius", "lu": "Europe/Luxembourg", "lv": "Europe/Riga", "ma": "Africa/Casablanca", "mc": "Europe/Monaco", "me": "Europe/Podgorica",
	"mk": "Europe/Skopje", "mt": "Europe/Malta", "ng": "Africa/Lagos", "nl": "Europe/Amsterdam", "no": "Europe/Oslo", "np": "Asia/Kathmandu", "pe": "America/Lima",
	"ph": "Asia/Manila", "pk": "Asia/Karachi", "pl": "Europe/Warsaw", "ro": "Europe/Bucharest", "rs": "Europe/Belgrade", "se": "Europe/Stockholm", "sg": "Asia/Singapore",
	"si": "Europe/Ljubljana", "sk": "Europe/Bratislava", "sm": "Europe/San_Marino", "th": "Asia/Bangkok", "tn": "Africa/Tunis", "tr": "Europe/Istanbul", "tw": "Asia/Taipei",
	"uy": "America/Montevideo", "va": "Europe/Vatican", "vn": "Asia/Ho_Chi_Minh", "za": "Africa/Johannesburg",
}

const (
	// ownZoneMeters is how near the owner a place has to be to share the clock of this computer.
	ownZoneMeters = 100_000
	// degreesPerHour is how far the sun's time moves in an hour; a zone may differ from it by zoneSlack hours. It finds islands far from their country.
	degreesPerHour = 15
	zoneSlack      = 3
)

// zoneOf is the time zone of a place, or nil when it is not known for certain.
func zoneOf(country string, at Point, own *Point) *time.Location {
	if own != nil && own.metersTo(at) <= ownZoneMeters {
		return time.Local
	}
	name, ok := countryZones[country]
	if !ok {
		return nil
	}
	zone, err := time.LoadLocation(name)
	if err != nil {
		return nil
	}
	_, offset := time.Date(2026, 1, 1, 0, 0, 0, 0, zone).Zone()
	if off := at.Lon/degreesPerHour - float64(offset)/3600; off > zoneSlack || off < -zoneSlack {
		return nil
	}
	return zone
}
