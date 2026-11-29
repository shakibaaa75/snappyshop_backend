package useragent

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		name  string
		ua    string
		hints Hints
		want  Info
	}{
		{
			name: "chrome on mac",
			ua:   "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			want: Info{Desktop, "Mac", "macOS", "Chrome"},
		},
		{
			name: "safari on iphone",
			ua:   "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Mobile/15E148 Safari/604.1",
			want: Info{Mobile, "iPhone", "iOS", "Safari"},
		},
		{
			name: "chrome on iphone",
			ua:   "Mozilla/5.0 (iPhone; CPU iPhone OS 17_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/124.0.6367.88 Mobile/15E148 Safari/604.1",
			want: Info{Mobile, "iPhone", "iOS", "Chrome"},
		},
		{
			name: "chrome on windows",
			ua:   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			want: Info{Desktop, "Windows PC", "Windows", "Chrome"},
		},
		{
			name: "edge on windows via UA",
			ua:   "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36 Edg/124.0.2478.67",
			want: Info{Desktop, "Windows PC", "Windows", "Edge"},
		},
		{
			name:  "edge via client hints",
			ua:    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			hints: Hints{Brands: `"Chromium";v="124", "Microsoft Edge";v="124", "Not-A.Brand";v="99"`, Mobile: "?0", Platform: `"Windows"`},
			want:  Info{Desktop, "Windows PC", "Windows", "Edge"},
		},
		{
			name: "firefox on linux",
			ua:   "Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:125.0) Gecko/20100101 Firefox/125.0",
			want: Info{Desktop, "Linux PC", "Linux", "Firefox"},
		},
		{
			name: "reduced chrome UA on android phone",
			ua:   "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Mobile Safari/537.36",
			want: Info{Mobile, "Android phone", "Android", "Chrome"},
		},
		{
			name: "samsung internet with model",
			ua:   "Mozilla/5.0 (Linux; Android 13; SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/24.0 Chrome/117.0.0.0 Mobile Safari/537.36",
			want: Info{Mobile, "SM-S918B", "Android", "Samsung Internet"},
		},
		{
			name: "android tablet",
			ua:   "Mozilla/5.0 (Linux; Android 13; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			want: Info{Tablet, "Android tablet", "Android", "Chrome"},
		},
		{
			name: "ipad",
			ua:   "Mozilla/5.0 (iPad; CPU OS 16_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/16.6 Mobile/15E148 Safari/604.1",
			want: Info{Tablet, "iPad", "iPadOS", "Safari"},
		},
		{
			name: "chromebook",
			ua:   "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
			want: Info{Desktop, "Chromebook", "ChromeOS", "Chrome"},
		},
		{
			name: "safari on mac",
			ua:   "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15",
			want: Info{Desktop, "Mac", "macOS", "Safari"},
		},
		{
			name: "server-side caller",
			ua:   "node",
			want: Info{Unknown, "Unknown device", "", ""},
		},
		{
			name: "empty",
			want: Info{Unknown, "Unknown device", "", ""},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Parse(c.ua, c.hints); got != c.want {
				t.Fatalf("Parse() = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestLabel(t *testing.T) {
	if got := (Info{Browser: "Chrome", OS: "macOS"}).Label(); got != "Chrome · macOS" {
		t.Fatalf("got %q", got)
	}
	if got := (Info{OS: "iOS"}).Label(); got != "iOS" {
		t.Fatalf("got %q", got)
	}
}

func TestParseIgnoresHugeInput(t *testing.T) {
	huge := make([]byte, 10000)
	for i := range huge {
		huge[i] = 'a'
	}
	if got := Parse(string(huge), Hints{Brands: string(huge)}); got.DeviceType != Unknown {
		t.Fatalf("got %+v", got)
	}
}
