package netaudit

import (
	"testing"
	"time"

	"llm-proxy/models"
)

// "Two addresses answer as one device" is only of use when the page can say which.
func TestOverviewOf_NamesTheSharedAddresses(t *testing.T) {
	shared := []models.SharedMAC{{MAC: "02:00:00:00:00:05", IPs: []string{"192.0.2.5", "192.0.2.9"}}}
	o := OverviewOf(OverviewInput{Now: time.Now(), Inventory: models.DeviceInventory{Shared: shared}})
	if !o.SharedAddress || len(o.Shared) != 1 || o.Shared[0].MAC != shared[0].MAC || len(o.Shared[0].IPs) != 2 {
		t.Errorf("shared = %v %+v, want the one device with its two addresses", o.SharedAddress, o.Shared)
	}
}
