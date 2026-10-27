package wa

import (
	"testing"
	"time"

	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestBuildPinMessage(t *testing.T) {
	key := &waCommon.MessageKey{ID: proto.String("ABC"), FromMe: proto.Bool(true)}
	now := time.UnixMilli(1700000000000)

	pin := BuildPinMessage(key, true, 30*24*time.Hour, now)
	p := pin.GetPinInChatMessage()
	if p.GetType() != waE2E.PinInChatMessage_PIN_FOR_ALL || p.GetKey().GetID() != "ABC" || p.GetSenderTimestampMS() != now.UnixMilli() {
		t.Fatalf("pin message = %v", p)
	}
	if got := pin.GetMessageContextInfo().GetMessageAddOnDurationInSecs(); got != 2592000 {
		t.Fatalf("pin duration = %d", got)
	}

	unpin := BuildPinMessage(key, false, 0, now)
	if unpin.GetPinInChatMessage().GetType() != waE2E.PinInChatMessage_UNPIN_FOR_ALL || unpin.GetMessageContextInfo() != nil {
		t.Fatalf("unpin message = %v", unpin)
	}
}
