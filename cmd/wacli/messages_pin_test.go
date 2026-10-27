package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/openclaw/wacli/internal/lock"
	"github.com/openclaw/wacli/internal/store"
)

func TestParsePinDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{
		"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour, "": 30 * 24 * time.Hour,
	} {
		got, err := parsePinDuration(in)
		if err != nil || got != want {
			t.Fatalf("parsePinDuration(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parsePinDuration("3d"); err == nil {
		t.Fatal("parsePinDuration(3d) accepted an unsupported duration")
	}
}

func TestPinTargetSender(t *testing.T) {
	own, err := pinTargetSender(store.Message{FromMe: true, SenderJID: "1@s.whatsapp.net"})
	if err != nil || !own.IsEmpty() {
		t.Fatalf("own message sender = %v, %v; want empty", own, err)
	}
	other, err := pinTargetSender(store.Message{SenderJID: "2@s.whatsapp.net"})
	if err != nil || other.String() != "2@s.whatsapp.net" {
		t.Fatalf("other sender = %v, %v", other, err)
	}
}

func TestExecuteDelegatedSendAcceptsMessagePinKinds(t *testing.T) {
	for _, kind := range []string{messagePinKind, messageUnpinKind} {
		func() {
			// Reaching app use proves the daemon dispatcher recognized the kind.
			defer func() { _ = recover() }()
			_, err := executeDelegatedSend(context.Background(), nil, sendDelegateRequest{
				Version: sendDelegateVersion, Kind: kind, To: "123@s.whatsapp.net", ID: "ABC",
				PinDurationMS: durationMillis(30 * 24 * time.Hour),
			})
			if err != nil && strings.Contains(err.Error(), "unsupported send kind") {
				t.Fatalf("%s rejected as unsupported kind: %v", kind, err)
			}
		}()
	}
}

func TestMessagesPinDelegatesThroughSendSocketWhenStoreLocked(t *testing.T) {
	skipPresenceDelegateSocketTestOnUnsupportedOS(t)
	storeDir := shortPresenceDelegateStoreDir(t)
	lk, err := lock.Acquire(storeDir)
	if err != nil {
		t.Fatalf("lock store: %v", err)
	}
	defer lk.Release()

	server := startPresenceDelegateTestSocket(t, storeDir, func(req sendDelegateRequest) sendDelegateResponse {
		return sendDelegateResponse{OK: true, Sent: true, To: "123@g.us", ID: "sent-id", Target: req.ID}
	})
	defer server.stop()

	stdout, stderr, err := runPresenceDelegateHelper(t, []string{
		"--store", storeDir, "--json", "--timeout", "750ms",
		"messages", "pin", "--chat", "123@g.us", "--id", "ABC", "--duration", "7d", "--post-send-wait", "0",
	})
	if err != nil {
		t.Fatalf("messages pin failed: %v stdout=%q stderr=%q", err, stdout, stderr)
	}
	req := server.nextRequest(t)
	if req.Kind != messagePinKind || req.To != "123@g.us" || req.ID != "ABC" {
		t.Fatalf("delegate request = %+v", req)
	}
	if req.PinDurationMS != durationMillis(7*24*time.Hour) {
		t.Fatalf("pin duration = %dms", req.PinDurationMS)
	}
	for _, want := range []string{`"pinned":true`, `"id":"sent-id"`, `"target":"ABC"`, `"duration_seconds":604800`} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("stdout %q missing %s", stdout, want)
		}
	}
}
