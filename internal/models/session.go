package models

import "time"

// Session is one signed-in device. It is stored in the "sessions" collection.
//
// The session ID is the refresh-token family ID: every refresh token rotated
// from one sign-in shares it, and every access token carries it in its "sid"
// claim. Revoking the session therefore cuts off both the refresh chain and
// any access token that is still within its lifetime.
type Session struct {
	ID                string `bson:"_id"`
	UserID            string `bson:"userId"`
	CredentialVersion string `bson:"credentialVersion,omitempty"`

	// DeviceIDHash is a SHA-256 of the random first-party "device_id" cookie,
	// used only to recognise a browser that signed in before (new-device
	// alerts). It is not derived from anything about the device itself.
	DeviceIDHash string `bson:"deviceIdHash,omitempty"`

	DeviceType string `bson:"deviceType"`        // desktop | mobile | tablet | unknown
	DeviceName string `bson:"deviceName"`        // "Mac", "iPhone", "Windows PC", ...
	OS         string `bson:"os,omitempty"`      // "macOS", "iOS", ...
	Browser    string `bson:"browser,omitempty"` // "Chrome", "Safari", ...
	UserAgent  string `bson:"userAgent,omitempty"`
	IP         string `bson:"ip,omitempty"`
	// Location is approximate ("Dhaka, Bangladesh"), taken from headers set by
	// a trusted edge proxy. Empty when unknown. Never GPS.
	Location string `bson:"location,omitempty"`

	CreatedAt    time.Time  `bson:"createdAt"`    // sign-in time
	LastActiveAt time.Time  `bson:"lastActiveAt"` // updated at most once per activity interval
	ExpiresAt    time.Time  `bson:"expiresAt"`    // slides forward on every refresh
	RevokedAt    *time.Time `bson:"revokedAt,omitempty"`
	RevokeReason string     `bson:"revokeReason,omitempty"`
}

// Reasons a session was ended.
const (
	SessionRevokedLogout     = "logout"       // signed out on that device
	SessionRevokedByUser     = "user"         // "Sign out" on the Devices page
	SessionRevokedOthers     = "user_others"  // "Sign out of all other devices"
	SessionRevokedReuse      = "token_reuse"  // a rotated refresh token was replayed
	SessionRevokedCredential = "credentials"  // password changed / reset
	SessionRevokedAdmin      = "admin"        // account suspended, banned or force-logged-out
	SessionRevokedAccount    = "account_gone" // user no longer exists
)

// Active reports whether the session can still be used at now.
func (s *Session) Active(now time.Time) bool {
	return s != nil && s.RevokedAt == nil && s.ExpiresAt.After(now)
}
