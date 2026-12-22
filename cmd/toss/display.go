package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"
	"golang.org/x/term"
)

// formatLink wraps url in an OSC 8 terminal hyperlink with underline styling when w is a TTY.
func formatLink(w io.Writer, url string) string {
	if f, ok := w.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		return fmt.Sprintf("\x1b]8;;%s\x1b\\\x1b[4m%s\x1b[24m\x1b]8;;\x1b\\", url, url)
	}
	return url
}

// renderQR renders content as a compact Unicode half-block QR code suitable for
// both dark and light terminal themes.
func renderQR(content string) (string, error) {
	q, err := qrcode.New(content, qrcode.Low)
	if err != nil {
		return "", err
	}
	q.DisableBorder = true
	bm := q.Bitmap()
	if len(bm) == 0 {
		return "", nil
	}

	// Add a 2-module white quiet zone around the QR bitmap for reliable scanning.
	const quiet = 2
	h := len(bm) + 2*quiet
	w := len(bm[0]) + 2*quiet

	at := func(r, c int) bool {
		br, bc := r-quiet, c-quiet
		if br < 0 || br >= len(bm) || bc < 0 || bc >= len(bm[0]) {
			return false // white quiet zone
		}
		return bm[br][bc]
	}

	var b strings.Builder
	for r := 0; r < h; r += 2 {
		// Black foreground on white background so every phone camera scans
		// cleanly regardless of the terminal's color theme.
		b.WriteString("  \x1b[30;47m")
		for c := 0; c < w; c++ {
			top := at(r, c)
			bot := false
			if r+1 < h {
				bot = at(r+1, c)
			}
			switch {
			case top && bot:
				b.WriteRune('█')
			case top && !bot:
				b.WriteRune('▀')
			case !top && bot:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String(), nil
}

func formatUptime(d time.Duration) string {
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		m := int(d.Minutes())
		s := int(d.Seconds()) % 60
		return fmt.Sprintf("%dm%ds", m, s)
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh%dm", h, m)
}
