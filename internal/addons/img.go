// img.go porta addons/img.js: describe imágenes con la API multimodal de
// DeepSeek.
package addons

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"

	"whatsbot-go/internal/core"
)

const imgSystemInstruction = "Describe esta imagen detalladamente. Si la imagen contiene texto, es de suma importancia que lo extraigas y lo proporciones textualmente tal cual aparece."

// imgHTTP e imgChat son inyectables en las pruebas.
var imgHTTP = http.DefaultClient

var imgDownload = func(ctx *core.Context, quoted bool) ([]byte, error) {
	if quoted {
		return ctx.DownloadQuoted()
	}
	return ctx.DownloadMedia()
}

var imgChat = func(dataURL, prompt string) (string, error) {
	return llmChat(context.Background(), llmRequest{
		Messages: []any{map[string]any{
			"role": "user",
			"content": []map[string]any{
				{"type": "text", "text": prompt},
				{"type": "image_url", "image_url": map[string]string{"url": dataURL}},
			},
		}},
		Timeout:       90 * time.Second,
		HTTP:          imgHTTP,
		FallbackModel: "deepseek-chat",
	})
}

// Img porta los comandos .img y .vision.
type Img struct{}

// Commands cumple core.Addon.
func (Img) Commands() []string { return []string{"img", "vision"} }

// Handle describe la imagen adjunta o citada.
func (i Img) Handle(ctx *core.Context) error {
	if ctx == nil {
		return nil
	}

	imageMsg, quoted, ok := imgPickImage(ctx)
	if !ok {
		return ctx.React("❓")
	}

	if reactErr := ctx.React("👁️"); reactErr != nil {
		return reactErr
	}

	buffer, err := imgDownload(ctx, quoted)
	if err != nil || len(buffer) == 0 {
		if err == nil {
			err = fmt.Errorf("imagen vacía")
		}
		return imgFail(ctx, err)
	}

	base64Image := base64.StdEncoding.EncodeToString(buffer)
	mimeType := imageMsg.GetMimetype()
	if mimeType == "" {
		mimeType = "image/jpeg"
	}
	dataURL := "data:" + mimeType + ";base64," + base64Image

	userArgs := strings.TrimSpace(strings.Join(ctx.Args, " "))
	finalPrompt := imgSystemInstruction
	if userArgs != "" {
		finalPrompt += "\n\nInstrucción adicional del usuario: " + userArgs
	}

	description, err := imgChat(dataURL, finalPrompt)
	if err != nil {
		return imgFail(ctx, err)
	}

	if err := ctx.Reply("📸 \n\n" + description); err != nil {
		return err
	}
	return ctx.React("✅")
}

func imgPickImage(ctx *core.Context) (*waE2E.ImageMessage, bool, bool) {
	if ctx.Message != nil && ctx.Message.Message != nil {
		if img := ctx.Message.Message.GetImageMessage(); img != nil {
			return img, false, true
		}
	}
	if quoted := ctx.QuotedMessage(); quoted != nil {
		if img := quoted.GetImageMessage(); img != nil {
			return img, true, true
		}
	}
	return nil, false, false
}

func imgFail(ctx *core.Context, err error) error {
	fmt.Printf("Error en addon de imagen (img.js): %v\n", err)
	if reactErr := ctx.React("❌"); reactErr != nil {
		return reactErr
	}
	return ctx.Reply("⚠️ No se pudo procesar la imagen.\nDetalle: " + err.Error())
}

func init() { core.Register(Img{}) }
