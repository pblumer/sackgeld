package notifications

import "testing"

func TestValidEndpointPreventsSSRF(t *testing.T) {
	s := &Service{}
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://fcm.googleapis.com/fcm/send/abc", true},
		{"https://updates.push.services.mozilla.com/wpush/v2/abc", true},
		{"https://web.push.apple.com/abc", true},
		{"http://fcm.googleapis.com/fcm/send/abc", false},    // not https
		{"https://localhost/x", false},                       // internal host
		{"https://127.0.0.1/x", false},                       // IP address
		{"https://169.254.169.254/latest/meta-data", false},  // cloud metadata
		{"https://evil.example/fcm.googleapis.com", false},   // host not allowlisted
		{"https://fcm.googleapis.com.evil.example/x", false}, // suffix trick
		{"https://user:pw@fcm.googleapis.com/x", false},      // credentials
		{"https://notfcm.googleapis.comx/x", false},          // lookalike
		{"https://xfcm.googleapis.com/x", false},             // not a subdomain
		{"", false},
	} {
		if got := s.ValidEndpoint(tc.url); got != tc.want {
			t.Errorf("ValidEndpoint(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}
}
