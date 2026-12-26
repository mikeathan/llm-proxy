package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"llm-proxy/internal/core/devicejoin"
	"llm-proxy/internal/core/netaudit"
	"llm-proxy/internal/core/netaudit/names"
	"llm-proxy/models"
)

// DeviceInventory is what the operator can do with the devices seen on the network: look, name, approve, forget, and
// confirm the router's hardware address. *netaudit.Inventory satisfies it.
type DeviceInventory interface {
	View() (models.DeviceInventory, error)
	Name(mac, name string) error
	Approve(mac string) error
	Forget(mac string) error
	ConfirmGateway() error
	SetImportant(mac string, important bool) error
	SetSkipSSHCheck(mac string, skip bool) error
	ClearProbe(mac, kind string) error
}

// PresenceControl is the presence check's settings and its status. The settings and the status come from two objects.
type PresenceControl interface {
	View() netaudit.PresenceView
	Set(enabled bool, minutes int) error
	Status() netaudit.PresenceStatus
}

// NameSuggestions are the names devices gave when asked, by hardware address. *names.Suggester satisfies it.
type NameSuggestions interface {
	All() map[string]string
	Dismiss(mac string) error
}

// PortRecords are the ports each device had open at its last completed scan, by hardware address. *netaudit.PortLog satisfies it.
type PortRecords interface {
	All() map[string]models.DevicePortRecord
}

// DNSSilence says which devices are online and ask the router's DNS for nothing, by hardware address. It reads the phone-home watch.
type DNSSilence interface {
	SilentDevices(inv models.DeviceInventory) map[string]bool
}

// AirJoin is what the air says of the inventory's devices (devicejoin.Join, ADR-0061): a state, and fixed facts by hardware address.
type AirJoin interface {
	View(ctx context.Context) models.AirView
}

// NetauditDevicesHandlers serve the device list and the presence check's settings.
type NetauditDevicesHandlers struct {
	air         AirJoin
	devices     DeviceInventory
	presence    PresenceControl
	suggestions NameSuggestions
	ports       PortRecords
	silence     DNSSilence
	vendors     netaudit.VendorLookup
	nearby      func() (models.NearbyState, error)
	self        func() []string
	sshLogins   SSHLoginRecords
	now         func() time.Time
}

// WithSuggestions has the list offer, for each device the operator has not named, the name it gave when asked.
func (h *NetauditDevicesHandlers) WithSuggestions(s NameSuggestions) *NetauditDevicesHandlers {
	h.suggestions = s
	return h
}

// WithDNSSilence has the list mark the devices that ask the router's DNS for nothing; without it no device is marked.
func (h *NetauditDevicesHandlers) WithDNSSilence(s DNSSilence) *NetauditDevicesHandlers {
	h.silence = s
	return h
}

// WithAir has the list carry what the air says of each device; without it the list says nothing of the air.
func (h *NetauditDevicesHandlers) WithAir(a AirJoin) *NetauditDevicesHandlers {
	h.air = a
	return h
}

// WithVendors has the list name the maker of each card; without it no maker is shown.
func (h *NetauditDevicesHandlers) WithVendors(v netaudit.VendorLookup) *NetauditDevicesHandlers {
	h.vendors = v
	return h
}

// WithNearby has the list read a device's kind from what it announced as well; without it the name, the maker and the ports decide.
func (h *NetauditDevicesHandlers) WithNearby(state func() (models.NearbyState, error)) *NetauditDevicesHandlers {
	h.nearby = state
	return h
}

// WithSelf has the list say which addresses are this computer's own; without it the page cannot tell and says nothing.
func (h *NetauditDevicesHandlers) WithSelf(addrs func() []string) *NetauditDevicesHandlers {
	h.self = addrs
	return h
}

// SSHLoginRecords is what each SSH server last answered: *netaudit.SSHLogins.
type SSHLoginRecords interface {
	All() ([]models.SSHLogin, error)
}

// WithSSHLogins has the list say, for each device, how its SSH servers let people sign in.
func (h *NetauditDevicesHandlers) WithSSHLogins(s SSHLoginRecords) *NetauditDevicesHandlers {
	h.sshLogins = s
	return h
}

// addSSHLogins puts each device's SSH answers on it. A record that cannot be read adds nothing: the page then says "not checked".
func (h *NetauditDevicesHandlers) addSSHLogins(view *netaudit.InventoryView) {
	if h.sshLogins == nil {
		return
	}
	all, err := h.sshLogins.All()
	if err != nil {
		return
	}
	for i, d := range view.Devices {
		for _, l := range all {
			if l.Device == d.IP {
				view.Devices[i].SSHLogins = append(view.Devices[i].SSHLogins, l)
			}
		}
	}
}

// WithPorts has the list show, beside each device, the ports it had open at its last completed scan.
func (h *NetauditDevicesHandlers) WithPorts(p PortRecords) *NetauditDevicesHandlers {
	h.ports = p
	return h
}

func NewNetauditDevicesHandlers(devices DeviceInventory, presence PresenceControl) *NetauditDevicesHandlers {
	return &NetauditDevicesHandlers{devices: devices, presence: presence, now: time.Now}
}

// List returns every device seen on the network, those that need a look first, and the router's hardware address.
func (h *NetauditDevicesHandlers) List(w http.ResponseWriter, r *http.Request) {
	inv, err := h.devices.View()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	view := netaudit.ViewOf(inv, h.now(), h.vendors)
	if h.suggestions != nil {
		offered := h.suggestions.All()
		for i, d := range view.Devices {
			if d.Name == "" {
				view.Devices[i].SuggestedName = offered[d.MAC]
			}
		}
	}
	h.addPorts(&view)
	h.addKinds(&view)
	h.addSSHLogins(&view)
	h.addSilence(&view, inv)
	h.addAir(r.Context(), &view)
	if h.self != nil {
		view.Self = netaudit.NearestFirst(h.self(), view.Gateway.IP)
	}
	respondJSON(w, view)
}

// addAir puts the air's state on the list and its facts on each device it has them for. A sensing stack that is off or could not be read adds
// only its state, so the page can say so once and never reads it as "not there".
func (h *NetauditDevicesHandlers) addAir(ctx context.Context, view *netaudit.InventoryView) {
	if h.air == nil {
		return
	}
	air := h.air.View(ctx)
	view.Air = &air
	for i, d := range view.Devices {
		if fact, ok := devicejoin.Of(air, d.MAC); ok {
			view.Devices[i].Air = &fact
		}
	}
}

// addSilence marks each device the watch calls silent.
func (h *NetauditDevicesHandlers) addSilence(view *netaudit.InventoryView, inv models.DeviceInventory) {
	if h.silence == nil {
		return
	}
	silent := h.silence.SilentDevices(inv)
	for i, d := range view.Devices {
		view.Devices[i].DNSSilent = silent[d.MAC]
	}
}

// addKinds puts what each device probably is on its entry. Nearby that cannot be read only leaves its evidence out.
func (h *NetauditDevicesHandlers) addKinds(view *netaudit.InventoryView) {
	services := map[string][]string{}
	if h.nearby != nil {
		if state, err := h.nearby(); err == nil {
			for _, d := range state.Devices {
				services[d.IP] = d.Services
			}
		}
	}
	netaudit.SetKinds(view, services)
}

// addPorts puts each scanned device's open ports on its entry.
func (h *NetauditDevicesHandlers) addPorts(view *netaudit.InventoryView) {
	if h.ports == nil {
		return
	}
	records := h.ports.All()
	for i, d := range view.Devices {
		rec, ok := records[d.MAC]
		if !ok {
			continue
		}
		for _, p := range rec.Ports {
			view.Devices[i].OpenPorts = append(view.Devices[i].OpenPorts, p.Port)
		}
		view.Devices[i].PortsScannedAt = rec.ScannedAt
	}
}

// deviceRequest changes one device. A name approves it too; Approved approves it without a name; Important marks it as one the
// attack paths treat as a prize (or clears the mark) and approves nothing.
type deviceRequest struct {
	Name      *string `json:"name"`
	Approved  *bool   `json:"approved"`
	Important *bool   `json:"important"`
	// SkipSSHCheck leaves the device out of the nightly SSH login check, or includes it again.
	SkipSSHCheck *bool `json:"skip_ssh_check"`
	// ClearProbe names a kept helper result to drop ("udp" or "os"). It changes nothing else on the device.
	ClearProbe *string `json:"clear_probe"`
}

// Update names a device (which approves it) or approves it. Neither field is a mistake.
func (h *NetauditDevicesHandlers) Update(w http.ResponseWriter, r *http.Request) {
	var req deviceRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	mac := r.PathValue("mac")
	var err error
	switch {
	case req.Name != nil:
		err = h.devices.Name(mac, *req.Name)
	case req.Approved != nil && *req.Approved:
		err = h.devices.Approve(mac)
	case req.Important != nil:
		err = h.devices.SetImportant(mac, *req.Important)
	case req.SkipSSHCheck != nil:
		err = h.devices.SetSkipSSHCheck(mac, *req.SkipSSHCheck)
	case req.ClearProbe != nil:
		err = h.devices.ClearProbe(mac, *req.ClearProbe)
	default:
		writeJSONError(w, http.StatusBadRequest, "say what to change: a name, approved, important, skip_ssh_check or clear_probe")
		return
	}
	h.respondChange(w, r, err)
}

// Forget removes a device from the list; if it is on the network it comes back as a new device.
func (h *NetauditDevicesHandlers) Forget(w http.ResponseWriter, r *http.Request) {
	h.respondChange(w, r, h.devices.Forget(r.PathValue("mac")))
}

// DismissSuggestion rejects the name a device gave when asked, so it is not offered again. It names nothing and approves
// nothing.
func (h *NetauditDevicesHandlers) DismissSuggestion(w http.ResponseWriter, r *http.Request) {
	if h.suggestions == nil {
		writeJSONError(w, http.StatusNotFound, names.ErrNoSuggestion.Error())
		return
	}
	h.respondChange(w, r, h.suggestions.Dismiss(r.PathValue("mac")))
}

// ConfirmGateway accepts the router's current hardware address as the right one. It silences the alarm for a spoofed
// router, so it is a step-up route.
func (h *NetauditDevicesHandlers) ConfirmGateway(w http.ResponseWriter, r *http.Request) {
	h.respondChange(w, r, h.devices.ConfirmGateway())
}

func (h *NetauditDevicesHandlers) respondChange(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		writeJSONError(w, deviceStatus(err), err.Error())
		return
	}
	h.List(w, r)
}

func deviceStatus(err error) int {
	switch {
	case errors.Is(err, netaudit.ErrBadMAC), errors.Is(err, netaudit.ErrBadDeviceName), errors.Is(err, netaudit.ErrBadProbeKind):
		return http.StatusBadRequest
	case errors.Is(err, netaudit.ErrNoSuchDevice), errors.Is(err, names.ErrNoSuggestion):
		return http.StatusNotFound
	}
	return http.StatusInternalServerError
}

// presenceResponse is the settings with what the check last did, so a check that cannot look says so.
type presenceResponse struct {
	netaudit.PresenceView
	netaudit.PresenceStatus
}

// GetPresence returns the presence check's settings and status.
func (h *NetauditDevicesHandlers) GetPresence(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, presenceResponse{h.presence.View(), h.presence.Status()})
}

// presenceRequest turns the check on or off and chooses how often it runs (0 is the default).
type presenceRequest struct {
	Enabled         bool `json:"enabled"`
	IntervalMinutes int  `json:"interval_minutes"`
}

// PutPresence saves the presence check's settings; an interval that is not one of the choices is a 400.
func (h *NetauditDevicesHandlers) PutPresence(w http.ResponseWriter, r *http.Request) {
	var req presenceRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if err := h.presence.Set(req.Enabled, req.IntervalMinutes); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, netaudit.ErrBadPresenceInterval) {
			status = http.StatusBadRequest
		}
		writeJSONError(w, status, err.Error())
		return
	}
	h.GetPresence(w, nil)
}
