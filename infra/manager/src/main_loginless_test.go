package main

import (
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

// withLoginless runs fn with the loginless flag forced to the given value and
// restores the previous resolver afterwards.
func withLoginless(t *testing.T, value bool, fn func()) {
	t.Helper()

	previous := loginlessMode
	loginlessMode = func() bool { return value }
	t.Cleanup(func() { loginlessMode = previous })

	fn()
}

func newRateLimitContext(remoteAddr string) echo.Context {
	request := httptest.NewRequest("POST", "/create", nil)
	request.RemoteAddr = remoteAddr

	return echo.New().NewContext(request, httptest.NewRecorder())
}

func TestRateLimitKeyUsesTokenWhenNotLoginless(t *testing.T) {
	withLoginless(t, false, func() {
		ctx := newRateLimitContext("203.0.113.9:4444")

		if got, want := rateLimitKey(ctx, "session-abc"), "token:session-abc"; got != want {
			t.Errorf("rateLimitKey = %q, want %q", got, want)
		}
	})
}

func TestRateLimitKeyUsesClientIPWhenLoginless(t *testing.T) {
	withLoginless(t, true, func() {
		ctx := newRateLimitContext("203.0.113.9:4444")

		if got, want := rateLimitKey(ctx, "session-abc"), "ip:203.0.113.9"; got != want {
			t.Errorf("rateLimitKey = %q, want %q", got, want)
		}
	})
}

func TestRateLimitKeyIgnoresRotatedSessionWhenLoginless(t *testing.T) {
	withLoginless(t, true, func() {
		first := rateLimitKey(newRateLimitContext("203.0.113.9:4444"), "session-one")
		second := rateLimitKey(newRateLimitContext("203.0.113.9:5555"), "session-two")

		if first != second {
			t.Errorf("rotating the session id changed the limiter key: %q vs %q", first, second)
		}
	})
}
