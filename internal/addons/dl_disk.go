package addons

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	dlFreeRatio = int64(60)
	dlTimeout   = 5 * time.Minute
	dlUserAgent = "Mozilla/5.0 (compatible; WhatsBotOnMySelf)"
)

var (
	dlHardCapBytes  = int64(2 * 1024 * 1024 * 1024)
	dlSendMaxBytes  = int64(200 * 1024 * 1024)
	dlHTTP          = &http.Client{}
	errDLHTML       = errors.New("la URL devuelve una página, no un archivo")
	dlTempRootFn    = func() string { return filepath.Join(os.TempDir(), "dl") }
	errDLTooBigSend = errors.New("el archivo es demasiado grande para enviarlo")
)

type dlFile struct {
	Path        string
	Filename    string
	ContentType string
	Size        int64
}

func dlFreeBytes(path string) (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
}

func dlBudget() (int64, error) {
	root := dlTempRootFn()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return 0, err
	}
	free, err := dlFreeBytes(root)
	if err != nil {
		return 0, err
	}
	budget := dlHardCapBytes
	if ratio := free * dlFreeRatio / 100; ratio < budget {
		budget = ratio
	}
	if budget <= 0 {
		return 0, fmt.Errorf("sin espacio libre suficiente")
	}
	return budget, nil
}

func dlFmtBytes(n int64) string {
	if n <= 0 {
		return "?"
	}
	if n >= 1024*1024*1024 {
		return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

func dlFilename(resp *http.Response, u *url.URL) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if name := strings.TrimSpace(params["filename"]); name != "" {
				return filepath.Base(name)
			}
		}
	}
	if base := filepath.Base(u.Path); base != "" && base != "." && base != "/" {
		return base
	}
	return "archivo"
}

// dlDirect descarga una URL directa con tope duro de disco. Si la URL es una
// página HTML devuelve errDLHTML para que el motor pruebe con yt-dlp.
func dlDirect(rawURL string) (dlFile, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return dlFile{}, fmt.Errorf("URL inválida")
	}
	budget, err := dlBudget()
	if err != nil {
		return dlFile{}, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), dlTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return dlFile{}, err
	}
	req.Header.Set("User-Agent", dlUserAgent)
	resp, err := dlHTTP.Do(req)
	if err != nil {
		return dlFile{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return dlFile{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if strings.HasPrefix(strings.ToLower(ct), "text/html") {
		return dlFile{}, errDLHTML
	}
	if resp.ContentLength > budget {
		return dlFile{}, fmt.Errorf("el archivo pesa %s y el límite es %s", dlFmtBytes(resp.ContentLength), dlFmtBytes(budget))
	}
	if resp.ContentLength > dlSendMaxBytes {
		return dlFile{}, errDLTooBigSend
	}

	root := dlTempRootFn()
	if err := os.MkdirAll(root, 0o700); err != nil {
		return dlFile{}, err
	}
	tmp, err := os.CreateTemp(root, "dl-*.part")
	if err != nil {
		return dlFile{}, err
	}
	path := tmp.Name()
	written, copyErr := io.Copy(tmp, io.LimitReader(resp.Body, budget+1))
	closeErr := tmp.Close()
	if copyErr != nil || closeErr != nil || written > budget {
		_ = os.Remove(path)
		if written > budget {
			return dlFile{}, fmt.Errorf("el archivo supera el límite de %s", dlFmtBytes(budget))
		}
		if copyErr != nil {
			return dlFile{}, copyErr
		}
		return dlFile{}, closeErr
	}
	return dlFile{Path: path, Filename: dlFilename(resp, u), ContentType: ct, Size: written}, nil
}
