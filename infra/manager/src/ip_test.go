package main

import (
	"net/http/httptest"
	"testing"
)

// The manager always sits behind the webui nginx, so the connection peer is the
// webui container and the player address only exists in X-Forwarded-For.
func TestPlayerIPExtractorReadsForwardedChain(t *testing.T) {
	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		want       string
	}{
		{
			name:       "single hop from the host nginx",
			remoteAddr: "172.27.0.5:41234",
			xff:        "203.0.113.7, 172.27.0.1",
			want:       "203.0.113.7",
		},
		{
			name:       "no forwarding header falls back to the peer",
			remoteAddr: "172.27.0.5:41234",
			xff:        "",
			want:       "172.27.0.5",
		},
		{
			name:       "forged prefix sent by the player is ignored",
			remoteAddr: "172.27.0.5:41234",
			xff:        "198.51.100.9, 203.0.113.7, 172.27.0.1",
			want:       "203.0.113.7",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/create", nil)
			request.RemoteAddr = tc.remoteAddr
			if tc.xff != "" {
				request.Header.Set("X-Forwarded-For", tc.xff)
			}

			if got := playerIPExtractor()(request); got != tc.want {
				t.Errorf("player ip = %q, want %q", got, tc.want)
			}
		})
	}
}
