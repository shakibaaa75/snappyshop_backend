package middleware

import (
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"shopbd/backend/internal/httpx"
	"shopbd/backend/internal/service"
	"shopbd/backend/internal/useragent"
)

// ClientContext stores a description of the client (User-Agent, the client
// hints browsers send by default, IP, approximate location and the device
// cookie) in the request context, for session records.
//
// Nothing extra is requested from the browser: no Accept-CH, no fingerprint,
// no GPS. Location is read only from headers a trusted edge proxy adds
// (Cloudflare, Vercel, CloudFront), and only when trustProxy is on, because
// anyone can send those headers straight to the API otherwise.
func ClientContext(trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ci := service.ClientInfo{
				UserAgent: r.Header.Get("User-Agent"),
				IP:        ClientIP(r, trustProxy),
				Hints: useragent.Hints{
					Brands:   r.Header.Get("Sec-CH-UA"),
					Mobile:   r.Header.Get("Sec-CH-UA-Mobile"),
					Platform: r.Header.Get("Sec-CH-UA-Platform"),
				},
			}
			if trustProxy {
				ci.Location = ApproxLocation(r.Header)
			}
			if c, err := r.Cookie(httpx.DeviceCookie); err == nil {
				ci.DeviceID = c.Value
			}
			next.ServeHTTP(w, r.WithContext(service.WithClientInfo(r.Context(), ci)))
		})
	}
}

// ApproxLocation builds "City, Country" from edge-proxy geo headers, or ""
// when none are present.
func ApproxLocation(h http.Header) string {
	city := firstHeader(h, "CF-IPCity", "X-Vercel-IP-City", "CloudFront-Viewer-City")
	country := strings.ToUpper(firstHeader(h, "CF-IPCountry", "X-Vercel-IP-Country", "CloudFront-Viewer-Country"))
	city = cleanPlace(city)
	countryName := ""
	if len(country) == 2 && country != "XX" && country != "T1" {
		countryName = countryNames[country]
		if countryName == "" {
			countryName = country
		}
	}
	switch {
	case city != "" && countryName != "":
		return city + ", " + countryName
	case countryName != "":
		return countryName
	}
	return city
}

func firstHeader(h http.Header, names ...string) string {
	for _, n := range names {
		if v := strings.TrimSpace(h.Get(n)); v != "" {
			return v
		}
	}
	return ""
}

// cleanPlace decodes (Vercel URL-encodes city names) and rejects anything
// that does not look like a place name.
func cleanPlace(v string) string {
	if v == "" || len(v) > 120 {
		return ""
	}
	if d, err := url.QueryUnescape(v); err == nil {
		v = d
	}
	v = strings.TrimSpace(v)
	if len([]rune(v)) > 60 {
		return ""
	}
	for _, r := range v {
		if !(unicode.IsLetter(r) || unicode.IsMark(r) || r == ' ' || r == '-' || r == '\'' || r == '.' || r == '(' || r == ')') {
			return ""
		}
	}
	return v
}

// countryNames covers the countries most visitors come from; any other code
// is shown as the two-letter code.
var countryNames = map[string]string{
	"AE": "United Arab Emirates", "AF": "Afghanistan", "AR": "Argentina", "AT": "Austria",
	"AU": "Australia", "BD": "Bangladesh", "BE": "Belgium", "BH": "Bahrain", "BR": "Brazil",
	"BT": "Bhutan", "CA": "Canada", "CH": "Switzerland", "CN": "China", "CZ": "Czechia",
	"DE": "Germany", "DK": "Denmark", "EG": "Egypt", "ES": "Spain", "FI": "Finland",
	"FR": "France", "GB": "United Kingdom", "GR": "Greece", "HK": "Hong Kong", "ID": "Indonesia",
	"IE": "Ireland", "IL": "Israel", "IN": "India", "IQ": "Iraq", "IR": "Iran", "IT": "Italy",
	"JO": "Jordan", "JP": "Japan", "KE": "Kenya", "KR": "South Korea", "KW": "Kuwait",
	"LB": "Lebanon", "LK": "Sri Lanka", "MA": "Morocco", "MM": "Myanmar", "MV": "Maldives",
	"MX": "Mexico", "MY": "Malaysia", "NG": "Nigeria", "NL": "Netherlands", "NO": "Norway",
	"NP": "Nepal", "NZ": "New Zealand", "OM": "Oman", "PH": "Philippines", "PK": "Pakistan",
	"PL": "Poland", "PT": "Portugal", "QA": "Qatar", "RO": "Romania", "RU": "Russia",
	"SA": "Saudi Arabia", "SE": "Sweden", "SG": "Singapore", "TH": "Thailand", "TR": "Türkiye",
	"TW": "Taiwan", "UA": "Ukraine", "US": "United States", "VN": "Vietnam", "ZA": "South Africa",
}
