package app

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	waCommon "go.mau.fi/whatsmeow/proto/waCommon"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

// A pin event arrives as two payloads with one ID: the group key first (stored as the "(message)"
// placeholder), then the pin. The row must end up named, so readers can skip it, and unread must not move.
func TestPinEventsAreNamedAndAddNoUnread(t *testing.T) {
	a := newTestApp(t)
	a.wa = newFakeWA()
	chat := types.NewJID("123456789", types.GroupServer)
	sender := types.NewJID("15551234567", types.DefaultUserServer)
	for id, tc := range map[string]struct {
		typ  waProto.PinInChatMessage_Type
		want string
	}{
		"pin":     {waProto.PinInChatMessage_PIN_FOR_ALL, "Pinned a message"},
		"unpin":   {waProto.PinInChatMessage_UNPIN_FOR_ALL, "Unpinned a message"},
		"unknown": {waProto.PinInChatMessage_UNKNOWN_TYPE, "(message)"},
	} {
		info := types.MessageInfo{
			MessageSource: types.MessageSource{Chat: chat, Sender: sender, IsGroup: true},
			ID:            id,
			Timestamp:     time.Date(2026, 12, 19, 7, 0, 0, 0, time.UTC),
		}
		var stored atomic.Int64
		for _, msg := range []*waProto.Message{
			{SenderKeyDistributionMessage: &waProto.SenderKeyDistributionMessage{GroupID: proto.String(chat.String())}},
			{PinInChatMessage: &waProto.PinInChatMessage{Type: tc.typ.Enum(), Key: &waCommon.MessageKey{ID: proto.String("target")}}},
		} {
			a.handleLiveSyncMessage(context.Background(), SyncOptions{}, &events.Message{Info: info, Message: msg}, &stored, nil, nil)
		}
		m, err := a.db.GetMessage(chat.String(), id)
		if err != nil || m.Text != "" || m.DisplayText != tc.want {
			t.Fatalf("%s: stored %q (text %q), err %v; want %q", id, m.DisplayText, m.Text, err, tc.want)
		}
	}
	c, err := a.db.GetChat(chat.String())
	if err != nil || c.UnreadCount != 0 {
		t.Fatalf("pin events moved unread: %+v, err %v", c, err)
	}
}
