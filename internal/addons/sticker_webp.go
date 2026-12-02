package addons

import (
	"encoding/binary"
	"fmt"
)

type webpChunk struct {
	id   string
	data []byte
}

func parseWebPChunks(webp []byte) ([]webpChunk, error) {
	if len(webp) < 12 || string(webp[0:4]) != "RIFF" || string(webp[8:12]) != "WEBP" {
		return nil, fmt.Errorf("webp inválido")
	}
	var chunks []webpChunk
	offset := 12
	for offset+8 <= len(webp) {
		id := string(webp[offset : offset+4])
		size := int(binary.LittleEndian.Uint32(webp[offset+4 : offset+8]))
		if size < 0 || offset+8+size > len(webp) {
			return nil, fmt.Errorf("chunk %s truncado", id)
		}
		payload := append([]byte(nil), webp[offset+8:offset+8+size]...)
		chunks = append(chunks, webpChunk{id: id, data: payload})
		offset += 8 + size + (size & 1)
	}
	return chunks, nil
}

func buildWebP(chunks []webpChunk) []byte {
	total := 4
	for _, chunk := range chunks {
		total += 8 + len(chunk.data) + (len(chunk.data) & 1)
	}
	out := make([]byte, 8+total)
	copy(out[0:4], "RIFF")
	binary.LittleEndian.PutUint32(out[4:8], uint32(total))
	copy(out[8:12], "WEBP")
	offset := 12
	for _, chunk := range chunks {
		copy(out[offset:offset+4], chunk.id)
		binary.LittleEndian.PutUint32(out[offset+4:offset+8], uint32(len(chunk.data)))
		copy(out[offset+8:], chunk.data)
		offset += 8 + len(chunk.data)
		if len(chunk.data)&1 == 1 {
			out[offset] = 0
			offset++
		}
	}
	return out
}

func webpChunkIndex(chunks []webpChunk, id string) int {
	for i, chunk := range chunks {
		if chunk.id == id {
			return i
		}
	}
	return -1
}

func webpHasChunk(chunks []webpChunk, id string) bool { return webpChunkIndex(chunks, id) >= 0 }

// stickerInjectEXIF añade el chunk EXIF y actualiza VP8X/RIFF en Go puro.
func stickerInjectEXIF(webp, exif []byte) ([]byte, error) {
	if len(exif) == 0 {
		return webp, nil
	}
	chunks, err := parseWebPChunks(webp)
	if err != nil {
		return nil, err
	}

	vp8xIndex := webpChunkIndex(chunks, "VP8X")
	var vp8x []byte
	if vp8xIndex >= 0 && len(chunks[vp8xIndex].data) >= 10 {
		vp8x = append([]byte(nil), chunks[vp8xIndex].data[:10]...)
	} else {
		w, h, ok := saWebPDims(webp)
		if !ok {
			return nil, fmt.Errorf("no se pudieron leer las dimensiones del WebP")
		}
		vp8x = make([]byte, 10)
		if webpHasChunk(chunks, "ANIM") || webpHasChunk(chunks, "ANMF") {
			vp8x[0] |= 0x02
		}
		if webpHasChunk(chunks, "ALPH") || webpHasChunk(chunks, "VP8L") {
			vp8x[0] |= 0x10
		}
		if webpHasChunk(chunks, "ICCP") {
			vp8x[0] |= 0x20
		}
		if webpHasChunk(chunks, "XMP ") {
			vp8x[0] |= 0x04
		}
		writeUint24(vp8x[4:7], w-1)
		writeUint24(vp8x[7:10], h-1)
	}
	vp8x[0] |= 0x08

	exifChunk := webpChunk{id: "EXIF", data: append([]byte(nil), exif...)}
	out := make([]webpChunk, 0, len(chunks)+2)
	if vp8xIndex >= 0 {
		for i, chunk := range chunks {
			if i == vp8xIndex {
				out = append(out, webpChunk{id: "VP8X", data: vp8x})
				continue
			}
			if chunk.id == "EXIF" {
				continue
			}
			out = append(out, chunk)
		}
	} else {
		out = append(out, webpChunk{id: "VP8X", data: vp8x})
		for _, chunk := range chunks {
			if chunk.id == "EXIF" {
				continue
			}
			out = append(out, chunk)
		}
	}
	out = append(out, exifChunk)
	return buildWebP(out), nil
}

func writeUint24(dst []byte, v int) {
	dst[0] = byte(v)
	dst[1] = byte(v >> 8)
	dst[2] = byte(v >> 16)
}
