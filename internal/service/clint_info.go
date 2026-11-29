package service

import (
	"context"

	"shopbd/backend/internal/useragent"
)

// ClientInfo describes the client behind a request: what a "Devices &
// sessions" page needs to show a person which of their devices signed in.
//
// The middleware fills it from the request (see middleware.ClientContext) and
// the service reads it when a session starts or is first recorded. Nothing
// here identifies hardware: the device ID is a random first-party cookie.
type ClientInfo struct {
	UserAgent string
	Hints     useragent.Hints
	// IP is the client address as resolved by the middleware (it only trusts
	// proxy headers when TRUST_PROXY is on).
	IP string
	// Location is approximate ("Dhaka, Bangladesh") and comes from headers set
	// by a trusted edge proxy. Empty when unknown.
	Location string
	// DeviceID is the raw "device_id" cookie value as sent by the browser. It
	// is untrusted: validDeviceID decides whether it is usable.
	DeviceID string
}

// LocationUnavailable is what the Devices & sessions list shows when no
// trustworthy location was recorded (no trusted proxy vouched for one, or the
// session predates location capture). It is applied when the list is built,
// not stored, so the new-device email still omits an unknown location.
const LocationUnavailable = "Location unavailable"

type clientInfoKey struct{}

// WithClientInfo returns a context carrying ci.
func WithClientInfo(ctx context.Context, ci ClientInfo) context.Context {
	return context.WithValue(ctx, clientInfoKey{}, ci)
}

// ClientInfoFrom returns the ClientInfo stored in ctx, or the zero value when
// there is none (background jobs, unit tests).
func ClientInfoFrom(ctx context.Context) ClientInfo {
	ci, _ := ctx.Value(clientInfoKey{}).(ClientInfo)
	return ci
}
