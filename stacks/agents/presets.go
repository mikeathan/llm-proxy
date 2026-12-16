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

	// The Blueair cloud of the air purifiers made since 2023 (the 311i Max / 3350i among them), EU accounts: the app signs in at SAP Gigya with
	// the account's email and password, trades the session for a short JWT, and trades that at Blueair's own API for the token every read sends.
	blueairAPI    = "https://hkgmr8v960.execute-api.eu-west-1.amazonaws.com/prod"
	blueairLogin  = "https://accounts.eu1.gigya.com"
	blueairAppKey = "3_qRseYzrUJl1VyxvSJANalu_kNgQ83swB1B9uzgms58--5w1ClVNmrFdsDnWVQQCl" // the app's public Gigya key, shipped in the app: not a secret
	// blueairEvery is the least time between two requests for one Blueair read: the cloud answers 229 or 429 to an app that asks more often.
	blueairEvery = 5 * 60
	// blueairStatus is a SenML list of every state and sensor of one purifier.
	blueairStatus = `{"deviceconfigquery":[{"id":"{Device}","r":{"r":["sensors"]}}],"includestates":true}`
)

// blueairSignIn is the app's sign-in, as the three steps it takes.
var blueairSignIn = &sources.SignIn{
	Secrets: []string{"email", "password"},
	Values:  []sources.PlainValue{{Name: "app_key", Value: blueairAppKey}},
	Steps: []sources.SignInStep{
		{
			Name: "login", Method: "POST", URL: blueairLogin + "/accounts.login", Body: sources.BodyForm,
			Fields: []sources.Pair{
				{Name: "apikey", Value: "{value:app_key}"}, {Name: "loginID", Value: "{secret:email}"},
				{Name: "password", Value: "{secret:password}"}, {Name: "targetEnv", Value: "mobile"},
			},
			Results: []sources.StepResult{{Name: "session_token", Path: "sessionInfo.sessionToken"}, {Name: "session_secret", Path: "sessionInfo.sessionSecret"}},
			Errors:  []sources.StepError{{Path: "errorCode", Equals: "206001", Says: "Your Blueair account is not fully set up: open the Blueair app, finish setting it up, then test again."}},
		},
		{
			Name: "jwt", Method: "POST", URL: blueairLogin + "/accounts.getJWT", Body: sources.BodyForm,
			Fields: []sources.Pair{
				{Name: "oauth_token", Value: "{step:session_token}"}, {Name: "secret", Value: "{step:session_secret}"}, {Name: "targetEnv", Value: "mobile"},
			},
			Results: []sources.StepResult{{Name: "id_token", Path: "id_token"}},
		},
		{
			Name: "token", Method: "POST", URL: blueairAPI + "/c/login",
			Headers: []sources.Pair{{Name: "idtoken", Value: "{step:id_token}"}, {Name: "Authorization", Value: "Bearer {step:id_token}"}},
			Results: []sources.StepResult{{Name: "access_token", Path: "access_token"}, {Name: "user_id", From: sources.FromClaim, Path: "access_token.username", Plain: true}},
		},
	},
	Send:    []sources.Pair{{Name: "Authorization", Value: "Bearer {step:access_token}"}},
	Limited: []int{229},
}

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
	{
		ID: "blueair", Title: "Blueair air purifier",
		About:   "Your Blueair purifiers from the Blueair cloud (EU accounts): fan speed, mode, filter life, and the air quality they measure (PM2.5, PM10, VOC, temperature, humidity).",
		KeyHelp: "Sign in with the email and password of your Blueair app account. They are sent only to Blueair's sign-in service, shown next to each.",
		Note:    "Kept for dashboard panels only, read at most every 5 minutes. The sign-in is kept in memory only. Reads the first purifier on the account: change Device under devices to read another.",
		Source: sources.Source{
			Name: "blueair", About: "Blueair: my air purifier and the air quality it measures", URL: blueairAPI, Enabled: true,
			Auth: mcpclient.Auth{Kind: mcpclient.AuthSteps}, SignIn: blueairSignIn,
			Every: blueairEvery, PanelsOnly: true, Category: "home",
			Reads: []sources.Read{
				{Name: "devices", About: "the purifiers on the account", Path: "/c/registered-devices", Fields: []sources.Field{{Label: "Device", Path: "devices[0].uuid"}}},
				{Name: "status", About: "every state and sensor of the purifier", From: "devices", Method: sources.MethodPost, Path: "/c/{auth:user_id}/r/initial", Body: blueairStatus},
				{Name: "air-hour", About: "air quality every 5 minutes over the last hour", From: "devices",
					Path: "/c/{auth:user_id}/r/telemetry/5m/historical?did={Device}&from={epoch:-1h}&to={epoch:now}&s=pm2_5&s=pm10&s=tVOC&s=t&s=h"},
			},
		},
		Evidence: "github.com/dahlb/blueair_api const.py (AWS_APIKEYS eu: accounts.eu1.gigya.com, hkgmr8v960, eu-west-1; 229 and 429 are rate limits), " +
			"http_aws_blueair.py (accounts.login and accounts.getJWT form fields, /prod/c/login with idtoken and Bearer, username claim, " +
			"registered-devices, /r/initial body, telemetry/5m/historical did/from/to/s), util_bootstrap.py (a device's id is uuid), read 2026-12-16",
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
