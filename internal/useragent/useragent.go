// Package useragent turns a browser's User-Agent header (and the low-entropy
// client hints every Chromium browser sends by default) into a readable device
// description for the "Devices & sessions" page: "Mac · Chrome · macOS".
//
// It is deliberately coarse. It never asks the browser for extra data (no
// Accept-CH for high-entropy hints, no fingerprinting), so it cannot tell a
// MacBook Air from an iMac. That is fine: the goal is that a person recognises
// their own devices, not that we identify hardware.
package useragent

import (
	"regexp"
	"strings"
)

// Device types.
const (
	Desktop = "desktop"
	Mobile  = "mobile"
	Tablet  = "tablet"
	Unknown = "unknown"
)

// Info is the parsed, display-ready description of a client.
type Info struct {
	DeviceType string // desktop | mobile | tablet | unknown
	DeviceName string // "Mac", "iPhone", "Windows PC", "Android phone", ...
	OS         string // "macOS", "iOS", "Windows", "Android", ...
	Browser    string // "Chrome", "Safari", "Firefox", "Edge", ...
}

// Hints are the client hints browsers send without being asked
// (Sec-CH-UA, Sec-CH-UA-Mobile, Sec-CH-UA-Platform). All optional.
type Hints struct {
	Brands   string // raw Sec-CH-UA
	Mobile   string // raw Sec-CH-UA-Mobile ("?0" / "?1")
	Platform string // raw Sec-CH-UA-Platform ("\"macOS\"")
}

var androidModel = regexp.MustCompile(`Android [\d.]+; ([^;)]+?)(?: Build/|\))`)

// Parse describes the client. Unknown parts stay "" except DeviceType, which
// is always one of the constants above.
func Parse(ua string, h Hints) Info {
	if len(ua) > 512 {
		ua = ua[:512]
	}
	info := Info{DeviceType: Unknown}
	info.OS = parseOS(ua)
	if p := unquote(h.Platform); p != "" {
		// The UA string is frozen in Chromium ("Windows NT 10.0" for Windows 11,
		// "Mac OS X 10_15_7" forever), the platform hint is not.
		info.OS = normalisePlatform(p)
	}
	info.Browser = parseBrowser(ua)
	if b := brandFromHints(h.Brands); b != "" {
		info.Browser = b
	}

	mobileHint := strings.TrimSpace(h.Mobile) == "?1"
	switch {
	case strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPod"):
		info.DeviceType, info.DeviceName, info.OS = Mobile, "iPhone", "iOS"
	case strings.Contains(ua, "iPad"):
		info.DeviceType, info.DeviceName, info.OS = Tablet, "iPad", "iPadOS"
	case info.OS == "Android":
		if strings.Contains(ua, "Mobile") || mobileHint {
			info.DeviceType, info.DeviceName = Mobile, "Android phone"
		} else {
			info.DeviceType, info.DeviceName = Tablet, "Android tablet"
		}
		if m := androidModel.FindStringSubmatch(ua); m != nil {
			if model := cleanModel(m[1]); model != "" {
				info.DeviceName = model
			}
		}
	case info.OS == "macOS":
		info.DeviceType, info.DeviceName = Desktop, "Mac"
	case info.OS == "Windows":
		info.DeviceType, info.DeviceName = Desktop, "Windows PC"
	case info.OS == "ChromeOS":
		info.DeviceType, info.DeviceName = Desktop, "Chromebook"
	case info.OS == "Linux":
		info.DeviceType, info.DeviceName = Desktop, "Linux PC"
		if mobileHint {
			info.DeviceType, info.DeviceName = Mobile, "Phone"
		}
	case mobileHint:
		info.DeviceType, info.DeviceName = Mobile, "Phone"
	}
	if info.DeviceName == "" {
		info.DeviceName = "Unknown device"
	}
	return info
}

// Label is the one-line "Chrome · macOS" text (either part may be missing).
func (i Info) Label() string {
	parts := make([]string, 0, 2)
	if i.Browser != "" {
		parts = append(parts, i.Browser)
	}
	if i.OS != "" {
		parts = append(parts, i.OS)
	}
	return strings.Join(parts, " · ")
}

func parseOS(ua string) string {
	switch {
	case strings.Contains(ua, "iPhone"), strings.Contains(ua, "iPod"):
		return "iOS"
	case strings.Contains(ua, "iPad"):
		return "iPadOS"
	case strings.Contains(ua, "Android"):
		return "Android"
	case strings.Contains(ua, "CrOS"):
		return "ChromeOS"
	case strings.Contains(ua, "Windows"):
		return "Windows"
	case strings.Contains(ua, "Macintosh"), strings.Contains(ua, "Mac OS X"):
		return "macOS"
	case strings.Contains(ua, "Linux"), strings.Contains(ua, "X11"):
		return "Linux"
	}
	return ""
}

// Order matters: Edge, Opera and Samsung Internet all also say "Chrome", and
// every iOS browser also says "Safari".
var browserTokens = []struct{ token, name string }{
	{"FBAN", "Facebook"},
	{"FBAV", "Facebook"},
	{"Instagram", "Instagram"},
	{"EdgiOS", "Edge"},
	{"EdgA/", "Edge"},
	{"Edg/", "Edge"},
	{"OPR/", "Opera"},
	{"OPiOS", "Opera"},
	{"Opera", "Opera"},
	{"SamsungBrowser", "Samsung Internet"},
	{"UCBrowser", "UC Browser"},
	{"YaBrowser", "Yandex Browser"},
	{"Vivaldi", "Vivaldi"},
	{"FxiOS", "Firefox"},
	{"Firefox/", "Firefox"},
	{"CriOS", "Chrome"},
	{"Chromium/", "Chromium"},
	{"Chrome/", "Chrome"},
}

func parseBrowser(ua string) string {
	for _, b := range browserTokens {
		if strings.Contains(ua, b.token) {
			return b.name
		}
	}
	if strings.Contains(ua, "Safari/") && (strings.Contains(ua, "Version/") || strings.Contains(ua, "Mobile/")) {
		return "Safari"
	}
	return ""
}

// brandFromHints picks the real browser out of Sec-CH-UA, e.g.
// `"Chromium";v="124", "Microsoft Edge";v="124", "Not-A.Brand";v="99"`.
func brandFromHints(raw string) string {
	if raw == "" || len(raw) > 512 {
		return ""
	}
	known := []struct{ brand, name string }{
		{"Microsoft Edge", "Edge"},
		{"Opera", "Opera"},
		{"Brave", "Brave"},
		{"Vivaldi", "Vivaldi"},
		{"Samsung Internet", "Samsung Internet"},
		{"YaBrowser", "Yandex Browser"},
		{"Google Chrome", "Chrome"},
	}
	for _, k := range known {
		if strings.Contains(raw, `"`+k.brand+`"`) {
			return k.name
		}
	}
	return ""
}

func normalisePlatform(p string) string {
	switch strings.ToLower(p) {
	case "macos":
		return "macOS"
	case "windows":
		return "Windows"
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "chrome os", "chromeos", "chromium os":
		return "ChromeOS"
	case "linux":
		return "Linux"
	}
	return ""
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	if len(s) > 32 {
		return ""
	}
	return s
}

// cleanModel keeps a readable Android model name and drops the placeholder
// ("K") that Chrome's reduced User-Agent uses, plus anything odd-looking.
func cleanModel(m string) string {
	m = strings.TrimSpace(m)
	if len(m) < 2 || len(m) > 40 || m == "K" || strings.HasPrefix(m, "wv") {
		return ""
	}
	for _, r := range m {
		if !(r == ' ' || r == '-' || r == '_' || r == '.' || r == '+' ||
			(r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return ""
		}
	}
	// Language tags that very old Android browsers put in that slot.
	if len(m) == 5 && m[2] == '-' {
		return ""
	}
	return m
}
