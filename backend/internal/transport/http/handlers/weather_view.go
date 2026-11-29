package handlers

import "llm-proxy/internal/core/weather"

// weatherProviderView describes one forecast service to the Settings screen, so the screen never hardcodes the list, a region label or whether a key is needed.
type weatherProviderView struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Region      string `json:"region,omitempty"`
	RequiresKey bool   `json:"requires_key"`
	KeyHelp     string `json:"key_help,omitempty"`
}

// weatherProviderOptions lists the forecast services in display order.
func weatherProviderOptions() []weatherProviderView {
	specs := weather.Specs()
	out := make([]weatherProviderView, len(specs))
	for i, s := range specs {
		out[i] = weatherProviderView{ID: string(s.ID), Label: s.Label, Region: s.Region, RequiresKey: s.RequiresKey, KeyHelp: s.KeyHelp}
	}
	return out
}
