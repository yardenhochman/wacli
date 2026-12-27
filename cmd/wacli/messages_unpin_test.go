package main

import (
	"strings"
	"testing"

	"github.com/openclaw/wacli/internal/lock"
)

func TestPinAliasesDelegateUpstreamPinRequest(t *testing.T) {
	skipPresenceDelegateSocketTestOnUnsupportedOS(t)
	for _, tc := range []struct {
		name    string
		args    []string
		unpin   bool
		seconds uint32
	}{
		{"pin --duration", []string{"pin", "--duration", "30d"}, false, 2592000},
		{"pin --for", []string{"pin", "--for", "24h"}, false, 86400},
		{"pin default", []string{"pin"}, false, 604800},
		{"unpin", []string{"unpin"}, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storeDir := shortPresenceDelegateStoreDir(t)
			lk, err := lock.Acquire(storeDir)
			if err != nil {
				t.Fatal(err)
			}
			defer lk.Release()
			server := startPresenceDelegateTestSocket(t, storeDir, func(req sendDelegateRequest) sendDelegateResponse {
				return sendDelegateResponse{OK: true, Sent: true, To: req.To, ID: "sent-id", Target: req.ID}
			})
			defer server.stop()

			args := append([]string{"--store", storeDir, "--json", "--timeout", "2s", "messages"}, tc.args...)
			args = append(args, "--chat", "123@g.us", "--id", "ABC", "--post-send-wait", "0")
			stdout, stderr, err := runPresenceDelegateHelper(t, args)
			if err != nil {
				t.Fatalf("%v stdout=%q stderr=%q", err, stdout, stderr)
			}
			req := server.nextRequest(t)
			if req.Kind != pinMessageKind || req.ID != "ABC" || req.Unpin != tc.unpin || req.PinSeconds != tc.seconds {
				t.Fatalf("delegate request = %+v", req)
			}
			want := `"pinned":true`
			if tc.unpin {
				want = `"pinned":false`
			}
			if !strings.Contains(stdout, want) {
				t.Fatalf("stdout %q missing %s", stdout, want)
			}
		})
	}
}
