package netaudit

import (
	"net"
	"slices"
	"strconv"
	"strings"

	"llm-proxy/models"
)

// Advice is what the page says to do about one finding: its title, its one-line fix and its guide. A check's own words are the
// default; a web finding says which page it is about, and a device the program knows the maker and kind of gets steps for it. The
// maker and kind only choose among texts written here: nothing a device sent reaches a guide.
type Advice struct {
	Title string
	Fix   string
	Guide *FixGuide
}

// DeviceFacts is what is known of the device a finding is about.
type DeviceFacts struct {
	Kind   DeviceKind
	Vendor string // the network card's maker, from the bundled IEEE registry
}

// family is a maker's devices that share a settings layout.
type family int

const (
	familyNone family = iota
	familyAsusRouter
	familyTapoCamera
)

const (
	vendorAsus   = "asus"
	vendorTPLink = "tp-link"
	upnpPort     = 1900
)

func familyOf(d DeviceFacts) family {
	vendor := strings.ToLower(d.Vendor)
	switch {
	case d.Kind == KindRouter && strings.Contains(vendor, vendorAsus):
		return familyAsusRouter
	case d.Kind == KindCamera && strings.Contains(vendor, vendorTPLink):
		return familyTapoCamera
	}
	return familyNone
}

// AdviceFor is the advice for a finding on a device. base gives the check's own guide, so a caller may build one for this computer.
func AdviceFor(f models.ScanFinding, d DeviceFacts, base func(check string) (FixGuide, bool)) Advice {
	out := Advice{Title: CheckTitle(f.Check), Fix: RemediationFor(f.Check)}
	if g, ok := base(f.Check); ok {
		out.Guide = &g
	}
	if f.Check == CheckWebExposure {
		webAdvice(f, &out)
	}
	if special, ok := deviceAdvice[familyOf(d)][f.Check]; ok && aboutThis(f) {
		out.Fix, out.Guide = special.fix, &special.guide
	}
	return out
}

// aboutThis holds a maker's words to what they describe: a UDP finding is theirs only when it is UPnP, a web finding only when
// what matched is a sign-in page.
func aboutThis(f models.ScanFinding) bool {
	switch f.Check {
	case CheckUDPService:
		return f.Port == upnpPort
	case CheckWebExposure:
		kind, ok := webKindOf(f.Matched)
		return ok && kind.title == webLogin.title
	}
	return true
}

type special struct {
	fix   string
	guide FixGuide
}

const (
	asusUPnPFix = "On the router, open WAN, then Internet Connection, and set Enable UPnP to No."
	asusCertFix = "The router makes this certificate itself. Use a free Let's Encrypt certificate (WAN, DDNS) or accept the finding."
	asusSSHFix  = "On the router, open Administration, then System: keep SSH on LAN only, add your key and set Allow Password Login to No."
)

var asusUPnPGuide = FixGuide{
	Steps: []string{
		"Sign in to the router's web page and open WAN, then Internet Connection.",
		"Set Enable UPnP to No and press Apply.",
		"Check the things that relied on it (game consoles, some cameras); forward a port by hand for any that need one.",
		"Run the scan again to confirm.",
	},
	Risk: "A game console or app that opened its own ports may not be reachable from outside until you forward a port for it.",
	Undo: "Set Enable UPnP back to Yes.",
}

var asusCertGuide = FixGuide{
	Steps: []string{
		"The certificate is the router's own. A browser warns about it even when it is not expired, so this matters most if you reach the router from outside.",
		"To replace it with a trusted one: open WAN, then DDNS, register a name and choose the free Let's Encrypt certificate. The router renews it itself. This needs a public internet address.",
		"If you only use the router on your own network, keep Enable Web Access from WAN at No (Administration, then System) and accept this finding.",
		"Update the router's firmware, then run the scan again.",
	},
	Risk: "Registering a name publishes it for your router's internet address.",
	Undo: "Turn DDNS off again, or choose None in the HTTPS/SSL Certificate field.",
}

var asusSSHGuide = FixGuide{
	Steps: []string{
		"Open Administration, then System, in the router's web page.",
		"Keep Enable SSH at LAN only (or No if you do not use it).",
		"Paste your public key into Authorized Keys and confirm a key login works in a new window.",
		"Set Allow Password Login to No and press Apply. Run the check again.",
	},
	Risk: "With password login off and no working key you cannot sign in over SSH; the web page still works.",
	Undo: "Set Allow Password Login back to Yes in the same place.",
}

var asusWebGuide = FixGuide{
	Steps: []string{
		"This is the router's own sign-in page. It is expected on your network.",
		"Open Administration, then System, and check Enable Web Access from WAN is No.",
		"Use a long password for the router, and keep its firmware updated.",
	},
	Risk: "None: these settings do not affect devices on your network.",
	Undo: "Set the option back.",
}

var tapoCertGuide = FixGuide{
	Steps: []string{
		"The camera makes this certificate itself. We know of no setting in the Tapo app that replaces it, so it cannot be fixed on the camera.",
		"Update the camera's firmware: in the Tapo app open the camera, then its settings, then Firmware Update.",
		"Do not forward the camera's ports to the internet; view it through the Tapo app.",
		"Then accept this finding with a note, so it is not listed again.",
	},
	Risk: "A firmware update restarts the camera; do not switch it off while it updates.",
	Undo: "Firmware cannot be rolled back.",
}

var tapoCertFix = "Not fixable on the camera: update its firmware in the Tapo app, keep it off the internet, then accept this."

var deviceAdvice = map[family]map[string]special{
	familyAsusRouter: {
		CheckUPnPEnabled:      {asusUPnPFix, asusUPnPGuide},
		CheckUDPService:       {asusUPnPFix, asusUPnPGuide},
		CheckCertExpired:      {asusCertFix, asusCertGuide},
		CheckCertExpiring:     {asusCertFix, asusCertGuide},
		CheckSelfSigned:       {asusCertFix, asusCertGuide},
		CheckSSHPasswordLogin: {asusSSHFix, asusSSHGuide},
		CheckWebExposure:      {"Nothing to fix if you use this page. Keep web access from the internet off and use a strong password.", asusWebGuide},
	},
	familyTapoCamera: {
		CheckTLSWeakKey:       {tapoCertFix, tapoCertGuide},
		CheckTLSWeakSignature: {tapoCertFix, tapoCertGuide},
		CheckSelfSigned:       {tapoCertFix, tapoCertGuide},
	},
}

// Web pages fall into a few kinds, each with its own advice.
type webKind struct {
	title string
	fix   string
	guide FixGuide
}

var webLogin = webKind{
	title: "Sign-in page on the network",
	fix:   "Expected for this kind of device. Use a strong password and keep it off the internet.",
	guide: FixGuide{
		Steps: []string{
			"This is the device's own sign-in page, so it is expected on your network.",
			"Make sure it has a strong password that is not the factory one.",
			"Do not forward its port to the internet. Accept the finding once you have checked.",
		},
		Risk: "None.", Undo: "Nothing to undo.",
	},
}

var webOpenPage = webKind{
	title: "A page that anyone on the network can read",
	fix:   "Open it to see what it shows; turn it off or limit it to this computer in the program's settings.",
	guide: FixGuide{
		Steps: []string{
			"Open the address below to see what it shows.",
			"In the program's settings, turn the page off, require a sign-in, or make it listen on localhost only.",
			"Restart the program and run the scan again.",
		},
		Risk: "Monitoring tools that read the page stop until you give them access again.",
		Undo: "Put the previous setting back and restart the program.",
	},
}

var webDefaultPage = webKind{
	title: "A web server's test page is still shown",
	fix:   "Put your own site there or stop the web server if you do not use it.",
	guide: FixGuide{
		Steps: []string{
			"Decide whether anything needs this web server.",
			"If not, stop it. If it does, replace the welcome page with your own content.",
			"Run the scan again.",
		},
		Commands: []GuideCommand{{platformLinux, "sudo systemctl disable --now nginx    # or apache2"}},
		Risk:     "Stopping it stops any site it serves.",
		Undo:     "sudo systemctl enable --now nginx    # or apache2",
	},
}

var webFolderFile = webKind{
	title: "A Mac folder-listing file is served",
	fix:   "Delete the .DS_Store files from the web folder and stop the server handing them out.",
	guide: FixGuide{
		Steps: []string{
			"Delete the .DS_Store files from the web server's folder.",
			"Add a rule in the web server that refuses requests for hidden files.",
			"Run the scan again.",
		},
		Commands: []GuideCommand{{platformLinux, "find /path/to/web/root -name .DS_Store -delete"}},
		Risk:     "None: the file only records how a Mac showed a folder.",
		Undo:     "Nothing to undo.",
	},
}

var webOpenPages = []string{"synology_api_list", "apache_status_page", "nginx_status_page", "metrics_exporter_page", "openapi_description"}

const (
	webFolderFileID = "ds_store_file"
	webDefaultMark  = "_default_page"
)

// webKindOf picks the advice of the most serious thing matched: a readable page before a test page before a sign-in page.
func webKindOf(ids []string) (webKind, bool) {
	has := func(want func(string) bool) bool { return slices.ContainsFunc(ids, want) }
	switch {
	case has(func(id string) bool { return slices.Contains(webOpenPages, id) }):
		return webOpenPage, true
	case has(func(id string) bool { return id == webFolderFileID }):
		return webFolderFile, true
	case has(func(id string) bool { return strings.HasSuffix(id, webDefaultMark) }):
		return webDefaultPage, true
	case len(ids) > 0:
		return webLogin, true
	}
	return webKind{}, false
}

// webAdvice names the finding after what was found. A finding stored before the matched ids were kept keeps the general words.
func webAdvice(f models.ScanFinding, out *Advice) {
	kind, ok := webKindOf(f.Matched)
	if !ok {
		return
	}
	out.Title, out.Fix, out.Guide = kind.title, kind.fix, &kind.guide
}

// webCheckPorts are the checks whose finding is about a web page or certificate, so it can be opened in a browser.
var webChecksWithPage = []string{CheckWebExposure, CheckSelfSigned, CheckCertExpired, CheckCertExpiring, CheckTLSWeakKey, CheckTLSWeakSignature}

const (
	addressLabel  = "Open it"
	httpsPortWeb  = 443
	httpsPortAlt  = 8443
	httpPortPlain = 80
)

// openPaths are the fixed paths of the pages that are not found at the root of the site, by the id of the web check that matched
// (stacks/network/webprobe). A check that asks two paths gives both, since which one answered is not kept.
var openPaths = map[string][]string{
	"synology_api_list":   {"/webapi/entry.cgi?api=SYNO.API.Info&version=1&method=query&query=all"},
	"apache_status_page":  {"/server-status", "/server-info"},
	"nginx_status_page":   {"/nginx_status", "/nginx-status"},
	"openapi_description": {"/openapi.json"},
	"ds_store_file":       {"/.DS_Store"},
}

// pathsOf is where to look for what matched: the fixed paths of the matches that have one, else the root.
func pathsOf(ids []string) []string {
	var out []string
	for _, id := range ids {
		out = append(out, openPaths[id]...)
	}
	if len(out) == 0 {
		return []string{"/"}
	}
	return out
}

// AddressDetails are the links to the page or secure service a finding is about, built from the address and port the scan used and
// this program's own paths; none for a finding with no page to open.
func AddressDetails(f models.ScanFinding) []models.FindingDetail {
	if !slices.Contains(webChecksWithPage, f.Check) || f.Port == 0 || net.ParseIP(f.Device) == nil {
		return nil
	}
	scheme := "http"
	if tls, _ := webService(f.Service); tls || f.Check != CheckWebExposure || f.Port == httpsPortWeb || f.Port == httpsPortAlt {
		scheme = "https"
	}
	if f.Port == httpPortPlain {
		scheme = "http"
	}
	var out []models.FindingDetail
	for _, path := range pathsOf(f.Matched) {
		out = append(out, models.FindingDetail{Label: addressLabel, Value: scheme + "://" + net.JoinHostPort(f.Device, strconv.Itoa(f.Port)) + path})
	}
	return out
}
