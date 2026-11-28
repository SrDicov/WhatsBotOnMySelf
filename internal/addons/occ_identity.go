package addons

import (
	"strings"

	"go.mau.fi/whatsmeow/proto/waE2E"

	"whatsbot-go/internal/core"
)

func occCleanName(name, phone string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "~" || name == "Usuario Oculto" || strings.HasPrefix(name, "~") || name == phone {
		return "~"
	}
	return name
}

func occIdentity(ctx *core.Context, quoted *waE2E.Message, targetRaw string) (name string, avatar []byte, quotedName, quotedText string) {
	if targetRaw == "" {
		targetRaw = ctx.ChatJID().String()
	}
	pureJID, userName, phone := citaResolveUser(ctx, targetRaw, ctx.ChatJID().String())
	name = occCleanName(userName, phone)
	if pureJID != "" {
		avatar, _ = citaFetchProfilePicture(ctx, pureJID)
	}
	if quoted != nil {
		if info := occContextInfo(quoted); info != nil {
			q := info.GetQuotedMessage()
			quotedText = occTextOf(q)
			if quotedText == "" {
				quotedText = occMediaPlaceholder(q)
			}
			qRaw := info.GetParticipant()
			if qRaw == "" {
				qRaw = targetRaw
			}
			_, qName, qPhone := citaResolveUser(ctx, qRaw, ctx.ChatJID().String())
			quotedName = occCleanName(qName, qPhone)
		}
	}
	return
}

func occContextInfo(msg *waE2E.Message) *waE2E.ContextInfo {
	msg = saUnwrapMessage(msg)
	if msg == nil {
		return nil
	}
	switch {
	case msg.GetExtendedTextMessage() != nil:
		return msg.GetExtendedTextMessage().GetContextInfo()
	case msg.GetImageMessage() != nil:
		return msg.GetImageMessage().GetContextInfo()
	case msg.GetVideoMessage() != nil:
		return msg.GetVideoMessage().GetContextInfo()
	case msg.GetAudioMessage() != nil:
		return msg.GetAudioMessage().GetContextInfo()
	case msg.GetDocumentMessage() != nil:
		return msg.GetDocumentMessage().GetContextInfo()
	case msg.GetStickerMessage() != nil:
		return msg.GetStickerMessage().GetContextInfo()
	}
	return nil
}
