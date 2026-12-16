package agents

import (
	"time"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/sources"
)

// A preset is a known service the owner can add without typing it in (ADR-0146): its base address, its sign-in, its reads and how often it may
// be read. "Add a known service" copies one into the source form; from then on it is the owner's own entry, tested and saved with the passphrase
// like any other. A preset never holds a key, and its text is shown to the owner only, never to a model.
//
// The list is data. A new service is a new entry, and new code only when it signs in a new way. A read's path is the service's own, from its
// documentation or its maker's example (Evidence); a value to pick out is added only once a real answer has been seen (the rule of
// panelTemplates), so a preset's reads start with no fields and the owner picks values from Test.
type preset struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	About string `json:"about"`
	// KeyHelp says where the owner makes the key, and KeyURL is that page.
	KeyHelp string `json:"key_help"`
	KeyURL  string `json:"key_url"`
	// Note is a fixed line the form shows beside the entry (what reaches where).
	Note   string         `json:"note,omitempty"`
	Source sources.Source `json:"-"`
	// Evidence is where the address, the sign-in and the paths were read.
	Evidence string `json:"-"`
}

// presetView is a preset as the form gets it: the entry in the shape the form edits.
type presetView struct {
	preset
	Entry sourceView `json:"entry"`
}

const (
	garminBase      = "https://personal.connectapi.garmin.com"
	garminTokenPath = "/personalapitoken-service/personal-api/personal-api-key/token"
	// garminEvery is the least time between two requests for one Garmin read: a watch syncs a few times an hour at most.
	garminEvery = 15 * 60
)

var presets = []preset{
	{
		ID: "garmin", Title: "Garmin Connect",
		About:   "Your own Garmin health and activity data: daily summary, sleep, HRV, Body Battery, stress, VO2 max and recent activities.",
		KeyHelp: "In Garmin Connect, open Settings, Personal API, and create a key (choose how long it lasts). It is shown once: paste it here.",
		KeyURL:  "https://connect.garmin.com/app/settings/personalApiToken",
		Note:    "Kept for dashboard panels only: the assistant does not read it in a chat unless you switch that on. The key is traded for a token that lasts a day, kept in memory only.",
		Source: sources.Source{
			Name: "garmin", About: "Garmin Connect: my daily health and activity data", URL: garminBase, Enabled: true,
			Auth:  mcpclient.Auth{Kind: mcpclient.AuthExchange, TokenPath: garminTokenPath, Scheme: "ApiKey"},
			Every: garminEvery, PanelsOnly: true, Category: "health",
			Reads: []sources.Read{
				{Name: "today", About: "today's daily summary", Path: "/usersummary-service/v2/dailysummaries?startDate={date:today}&endDate={date:today}"},
				{Name: "week", About: "daily summaries of the last 7 days", Path: "/usersummary-service/v2/dailysummaries?startDate={date:-6}&endDate={date:today}"},
				{Name: "sleep", About: "last night's sleep", Path: "/sleep-service/sleep/dailySleep?date={date:today}"},
				{Name: "sleep-week", About: "sleep of the last 7 nights", Path: "/sleep-service/sleep/dailySleepSummariesByDate?startDate={date:-6}&endDate={date:today}"},
				{Name: "hrv", About: "heart rate variability of the last 7 nights", Path: "/hrv-service/hrv/daily/{date:-6}/{date:today}"},
				{Name: "body-battery", About: "Body Battery of the last 7 days", Path: "/wellness-service/wellness/bodyBattery/reports/daily?startDate={date:-6}&endDate={date:today}"},
				{Name: "stress-week", About: "stress of the last 7 days", Path: "/usersummary-service/stats/stress/daily/{date:-6}/{date:today}"},
				{Name: "vo2max", About: "VO2 max of the last 30 days", Path: "/metrics-service/metrics/maxmet/daily/{date:-30}/{date:today}"},
				{Name: "activities", About: "the 10 latest activities", Path: "/activitylist-service/activities/search/activities?start=0&limit=10"},
			},
		},
		Evidence: "developer.garmin.com/gc-developer-program/personal/personal-faq (key, token exchange, 24 h token, pull only); " +
			"github.com/garmin/connect-personal-api-python auth.py (POST token path, Authorization: ApiKey <key>, bare JWT answer) and client.py (paths, YYYY-MM-DD dates), read 2026-12-15",
	},
}

// presetViews are the presets as the form gets them.
func presetViews() []presetView {
	out := make([]presetView, 0, len(presets))
	for _, p := range presets {
		v := viewOfSource(p.Source, time.Time{})
		v.Findings = nil
		out = append(out, presetView{preset: p, Entry: v})
	}
	return out
}
