package links

import (
	"regexp"
	"strings"
)

// DeviceDetector parses a User-Agent header into device type, OS, browser, and bot status.
type DeviceDetector interface {
	Detect(userAgent string) ClientDeviceProfile
}

var (
	botPattern    = regexp.MustCompile(`(?i)(bot|crawler|spider|slurp|facebookexternalhit|twitterbot|slackbot|whatsapp|telegrambot|curl|wget|python|guzzle)`)
	tabletPattern = regexp.MustCompile(`(?i)(ipad|tablet|kindle|playbook|silk)`)
	mobilePattern = regexp.MustCompile(`(?i)(mobile|iphone|ipod|android.*mobile|blackberry|bb10|windows phone|opera mini|iemobile)`)

	win10Pattern = regexp.MustCompile(`(?i)windows nt 10`)
	winPattern   = regexp.MustCompile(`(?i)windows nt`)
	iosPattern   = regexp.MustCompile(`(?i)(iphone|ipad|ipod)`)
	andPattern   = regexp.MustCompile(`(?i)android`)
	macPattern   = regexp.MustCompile(`(?i)(macintosh|mac os x)`)
	crosPattern  = regexp.MustCompile(`(?i)cros`)
	linuxPattern = regexp.MustCompile(`(?i)linux`)

	edgePattern    = regexp.MustCompile(`(?i)edg`)
	operaPattern   = regexp.MustCompile(`(?i)(opr|opera)`)
	chromePattern  = regexp.MustCompile(`(?i)(chrome|crios)`)
	firefoxPattern = regexp.MustCompile(`(?i)(firefox|fxios)`)
	safariPattern  = regexp.MustCompile(`(?i)safari`)
)

// LightweightAgentDetector implements SPEC.md section 5.2 in-memory User-Agent heuristics.
type LightweightAgentDetector struct{}

// Detect classifies userAgent into DeviceType, OS, Browser, and IsRobot without external UA databases.
func (LightweightAgentDetector) Detect(userAgent string) ClientDeviceProfile {
	if userAgent == "" {
		return ClientDeviceProfile{DeviceType: DeviceOther}
	}
	if botPattern.MatchString(userAgent) {
		return ClientDeviceProfile{DeviceType: DeviceBot, IsRobot: true}
	}
	return ClientDeviceProfile{
		DeviceType: detectDeviceType(userAgent),
		OS:         detectOperatingSystem(userAgent),
		Browser:    detectBrowser(userAgent),
		IsRobot:    false,
	}
}

func detectDeviceType(ua string) DeviceType {
	lower := strings.ToLower(ua)
	// RE2 lacks negative lookahead, so Android-without-Mobile and Windows-touch-without-Phone are checked explicitly.
	isAndroidTablet := strings.Contains(lower, "android") && !strings.Contains(lower, "mobile")
	isWindowsTablet := strings.Contains(lower, "windows") && !strings.Contains(lower, "phone") && strings.Contains(lower, "touch")
	if tabletPattern.MatchString(ua) || isAndroidTablet || isWindowsTablet {
		return DeviceTablet
	}
	if mobilePattern.MatchString(ua) {
		return DeviceMobile
	}
	return DeviceDesktop
}

func detectOperatingSystem(ua string) *string {
	switch {
	case win10Pattern.MatchString(ua):
		return strValuePtr("Windows 10/11")
	case winPattern.MatchString(ua):
		return strValuePtr("Windows")
	case iosPattern.MatchString(ua):
		return strValuePtr("iOS")
	case andPattern.MatchString(ua):
		return strValuePtr("Android")
	case macPattern.MatchString(ua):
		return strValuePtr("macOS")
	case crosPattern.MatchString(ua):
		return strValuePtr("ChromeOS")
	case linuxPattern.MatchString(ua):
		return strValuePtr("Linux")
	default:
		return nil
	}
}

func detectBrowser(ua string) *string {
	switch {
	case edgePattern.MatchString(ua):
		return strValuePtr("Edge")
	case operaPattern.MatchString(ua):
		return strValuePtr("Opera")
	case chromePattern.MatchString(ua):
		return strValuePtr("Chrome")
	case firefoxPattern.MatchString(ua):
		return strValuePtr("Firefox")
	case safariPattern.MatchString(ua):
		return strValuePtr("Safari")
	default:
		return nil
	}
}

func strValuePtr(v string) *string { return &v }
