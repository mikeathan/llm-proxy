package netaudit

import (
	"strings"
	"unicode"
)

// DeviceKind is what a device probably is, for the picture beside it in the device list. The ids are the ones the page already has words and
// icons for. It is a display hint only: no check, alert or prompt reads it, and an unknown kind is "", never a guess.
type DeviceKind string

const (
	KindRouter    DeviceKind = "router"
	KindPhone     DeviceKind = "phone"
	KindComputer  DeviceKind = "computer"
	KindTV        DeviceKind = "tv"
	KindSpeaker   DeviceKind = "speaker"
	KindSmartHome DeviceKind = "smart_home"
	KindCamera    DeviceKind = "camera"
	KindWearable  DeviceKind = "wearable"
	KindPrinter   DeviceKind = "printer"
	KindConsole   DeviceKind = "console"
)

// KindEvidence is what a kind is read from.
type KindEvidence struct {
	// Gateway is true for the router the network goes out through.
	Gateway bool
	// Name is what the operator called the device.
	Name string
	// Class is the evidence of the closed class table (maker, announced services, open ports).
	Class ClassEvidence
}

// kindWords are the words in the operator's own name for a device that say what it is, the more specific first. Each has to be whole words of
// the name. A word that means two things ("switch", "hub", "tab") is absent.
var kindWords = []struct {
	words string
	kind  DeviceKind
}{
	{"apple tv", KindTV}, {"fire tv", KindTV}, {"chromecast", KindTV}, {"roku", KindTV}, {"tv", KindTV}, {"television", KindTV},
	{"apple watch", KindWearable}, {"watch", KindWearable}, {"fitbit", KindWearable},
	{"doorbell", KindCamera}, {"camera", KindCamera}, {"cam", KindCamera},
	{"printer", KindPrinter},
	{"homepod", KindSpeaker}, {"sonos", KindSpeaker}, {"speaker", KindSpeaker}, {"echo", KindSpeaker}, {"nest mini", KindSpeaker},
	{"playstation", KindConsole}, {"ps4", KindConsole}, {"ps5", KindConsole}, {"xbox", KindConsole}, {"nintendo", KindConsole}, {"console", KindConsole},
	{"iphone", KindPhone}, {"ipad", KindPhone}, {"phone", KindPhone}, {"tablet", KindPhone}, {"pixel", KindPhone}, {"galaxy", KindPhone}, {"redmi", KindPhone},
	{"pad", KindPhone}, {"lenovo tab", KindPhone}, {"galaxy tab", KindPhone}, {"s23", KindPhone}, {"s24", KindPhone}, {"s25", KindPhone},
	{"macbook", KindComputer}, {"imac", KindComputer}, {"mac mini", KindComputer}, {"laptop", KindComputer}, {"desktop", KindComputer}, {"server", KindComputer}, {"nas", KindComputer}, {"pc", KindComputer},
	{"router", KindRouter}, {"access point", KindRouter}, {"zenwifi", KindRouter}, {"mesh", KindRouter},
	{"thermostat", KindSmartHome}, {"plug", KindSmartHome}, {"bulb", KindSmartHome}, {"light", KindSmartHome}, {"lamp", KindSmartHome}, {"sensor", KindSmartHome}, {"hive", KindSmartHome}, {"vacuum", KindSmartHome},
}

// kindMakers are makers that build one kind of device and are not in the class table, which is about administration services.
var kindMakers = map[string]DeviceKind{"nintendo": KindConsole}

var kindOfClass = map[DeviceClass]DeviceKind{ClassCamera: KindCamera, ClassPrinter: KindPrinter, ClassMedia: KindTV, ClassSmartHome: KindSmartHome}

// DeviceKindOf names the kind of a device: the router first, then the operator's own words, then the class table, then the maker.
func DeviceKindOf(e KindEvidence) DeviceKind {
	if e.Gateway {
		return KindRouter
	}
	name := spacedWords(e.Name)
	for _, w := range kindWords {
		if strings.Contains(name, " "+w.words+" ") {
			return w.kind
		}
	}
	if k, ok := kindOfClass[ClassOf(e.Class)]; ok {
		return k
	}
	for _, w := range strings.Fields(spacedWords(e.Class.Vendor)) {
		if k, ok := kindMakers[w]; ok {
			return k
		}
	}
	return ""
}

// spacedWords is the text in lower case with one space around every word, so whole words can be looked for in it.
func spacedWords(s string) string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return " " + strings.Join(fields, " ") + " "
}

// SetKinds puts what each device probably is on its entry, from its name, maker, open ports and what it announced (by address).
// The device list and the fix guides both use it, so they never disagree about what a device is.
func SetKinds(view *InventoryView, services map[string][]string) {
	for i, d := range view.Devices {
		view.Devices[i].Kind = DeviceKindOf(KindEvidence{
			Gateway: d.MAC == view.Gateway.MAC && d.MAC != "", Name: d.Name,
			Class: ClassEvidence{Vendor: d.Vendor, Services: services[d.IP], Ports: d.OpenPorts},
		})
	}
}
