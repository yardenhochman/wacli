package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/openclaw/wacli/internal/app"
	"github.com/openclaw/wacli/internal/out"
	"github.com/openclaw/wacli/internal/store"
	"github.com/openclaw/wacli/internal/wa"
	"github.com/spf13/cobra"
	"go.mau.fi/whatsmeow/types"
)

const (
	messagePinKind   = "message_pin"
	messageUnpinKind = "message_unpin"
)

func newMessagesPinCmd(flags *rootFlags) *cobra.Command {
	return newMessagePinCmd(flags, true)
}

func newMessagesUnpinCmd(flags *rootFlags) *cobra.Command {
	return newMessagePinCmd(flags, false)
}

func newMessagePinCmd(flags *rootFlags, pin bool) *cobra.Command {
	var chat, id, duration string
	postSendWait := postSendRetryReceiptWait
	use, short, kind := "pin", "Pin a message in its chat for everyone", messagePinKind
	if !pin {
		use, short, kind = "unpin", "Unpin a message in its chat for everyone", messageUnpinKind
	}

	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(chat) == "" || strings.TrimSpace(id) == "" {
				return fmt.Errorf("--chat and --id are required")
			}
			var dur time.Duration
			if pin {
				var err error
				if dur, err = parsePinDuration(duration); err != nil {
					return err
				}
			}
			if err := flags.requireWritable(); err != nil {
				return err
			}

			ctx, cancel := withTimeout(context.Background(), flags)
			defer cancel()

			a, lk, err := newApp(ctx, flags, true, false)
			if err != nil {
				resp, delegated, delegateErr := tryDelegateSend(ctx, flags, err, sendDelegateRequest{
					Kind:           kind,
					To:             chat,
					ID:             id,
					PinDurationMS:  durationMillis(dur),
					PostSendWaitMS: durationMillis(postSendWait),
				})
				if delegated {
					if delegateErr != nil {
						return delegateErr
					}
					return writeMessagePinOutput(flags, pin, resp.To, resp.ID, resp.Target, dur)
				}
				return err
			}
			defer closeApp(a, lk)

			if err := a.EnsureAuthed(ctx); err != nil {
				return err
			}
			if err := a.Connect(ctx, false, nil); err != nil {
				return err
			}
			resp, err := executeMessagePin(ctx, a, chat, id, pin, dur, postSendWait)
			if err != nil {
				return err
			}
			return writeMessagePinOutput(flags, pin, resp.To, resp.ID, resp.Target, dur)
		},
	}
	cmd.Flags().StringVar(&chat, "chat", "", "chat JID, phone number, or contact/group/chat name")
	cmd.Flags().StringVar(&id, "id", "", "message ID to "+use)
	if pin {
		cmd.Flags().StringVar(&duration, "duration", "30d", "how long the pin lasts: 24h, 7d, or 30d")
	}
	cmd.Flags().DurationVar(&postSendWait, "post-send-wait", postSendRetryReceiptWait, "keep the connection alive after send so retry receipts can be handled (0 disables)")
	return cmd
}

func parsePinDuration(s string) (time.Duration, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "24h", "1d":
		return 24 * time.Hour, nil
	case "7d":
		return 7 * 24 * time.Hour, nil
	case "30d", "":
		return 30 * 24 * time.Hour, nil
	}
	return 0, fmt.Errorf("invalid --duration %q: use 24h, 7d, or 30d", s)
}

// pinTargetSender is the sender for the pinned message key: empty for our own messages.
func pinTargetSender(msg store.Message) (types.JID, error) {
	if msg.FromMe || strings.TrimSpace(msg.SenderJID) == "" {
		return types.EmptyJID, nil
	}
	sender, err := types.ParseJID(msg.SenderJID)
	if err != nil {
		return types.EmptyJID, fmt.Errorf("stored sender JID is invalid: %w", err)
	}
	return sender, nil
}

func executeMessagePin(ctx context.Context, a *app.App, chat, id string, pin bool, dur time.Duration, postSendWait time.Duration) (sendDelegateResponse, error) {
	msg, chatJID, err := loadMessageMutationTarget(ctx, a, chat, id)
	if err != nil {
		return sendDelegateResponse{}, err
	}
	if msg.Revoked {
		return sendDelegateResponse{}, fmt.Errorf("message %s is deleted", msg.MsgID)
	}
	sender, err := pinTargetSender(msg)
	if err != nil {
		return sendDelegateResponse{}, err
	}
	if err := warnRapidSendIfNeeded(a.StoreDir(), time.Now().UTC(), os.Stderr); err != nil {
		return sendDelegateResponse{}, err
	}
	sentID, err := runSendOperation(ctx, reconnectForSend(a), func(ctx context.Context) (types.MessageID, error) {
		return a.WA().PinMessage(ctx, chatJID, sender, types.MessageID(msg.MsgID), pin, dur)
	})
	if err != nil {
		return sendDelegateResponse{}, err
	}
	waitForPostSendRetryReceipts(ctx, postSendWait)
	return sendDelegateResponse{OK: true, Sent: true, To: chatJID.String(), ID: string(sentID), Target: msg.MsgID}, nil
}

func executeDelegatedMessagePin(ctx context.Context, a *app.App, req sendDelegateRequest) (sendDelegateResponse, error) {
	pin := req.Kind == messagePinKind
	dur := millisDuration(req.PinDurationMS, 0)
	if pin && !wa.PinMessageDurations[dur] {
		return sendDelegateResponse{}, fmt.Errorf("pin duration must be 24h, 7d, or 30d")
	}
	return executeMessagePin(ctx, a, req.To, req.ID, pin, dur, millisDuration(req.PostSendWaitMS, 0))
}

func writeMessagePinOutput(flags *rootFlags, pin bool, to, sentID, target string, dur time.Duration) error {
	if flags.asJSON {
		body := map[string]any{"pinned": pin, "unpinned": !pin, "to": to, "id": sentID, "target": target}
		if pin {
			body["duration_seconds"] = int64(dur / time.Second)
		}
		return out.WriteJSON(os.Stdout, body)
	}
	if pin {
		fmt.Fprintf(os.Stdout, "Pinned message %s in %s for %s (id %s)\n", target, to, dur, sentID)
		return nil
	}
	fmt.Fprintf(os.Stdout, "Unpinned message %s in %s (id %s)\n", target, to, sentID)
	return nil
}
