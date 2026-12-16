package cli

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/schollz/progressbar/v3"
	"golang.org/x/term"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && f != nil && term.IsTerminal(int(f.Fd()))
}

func fileSize(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	size := float64(info.Size())
	if size < 1000 {
		return fmt.Sprintf(" (%d B)", info.Size())
	}
	for _, unit := range []string{"KB", "MB", "GB", "TB", "PB", "EB"} {
		size /= 1000
		if size < 1000 {
			return fmt.Sprintf(" (%.1f %s)", size, unit)
		}
	}
	return ""
}

type progress struct {
	columns int
	out     io.Writer
	bar     *progressbar.ProgressBar
	stage   string
	step    int
}

// TerminalText escapes control characters in paths and error messages.
func TerminalText(text string) string {
	var b strings.Builder
	for _, r := range text {
		if unicode.IsControl(r) {
			quoted := strconv.QuoteRune(r)
			b.WriteString(quoted[1 : len(quoted)-1])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func truncateLabel(label string, width int) string {
	if uniseg.StringWidth(label) <= width {
		return label
	}
	g := uniseg.NewGraphemes(label)
	for g.Next() {
		width -= g.Width()
		if width < 1 {
			start, _ := g.Positions()
			return label[:start] + "…"
		}
	}
	return label
}

func terminalColumns(out io.Writer) int {
	if f, ok := out.(*os.File); ok {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

func (p *progress) start(stage string, total int) {
	p.stage = stage
	if p.columns == 0 {
		p.columns = terminalColumns(p.out)
	}
	// Reserve the last column to avoid wrapping on redraw.
	available := p.columns - 1
	stage = TerminalText(stage)
	opts := []progressbar.Option{
		progressbar.OptionSetWriter(p.out),
		progressbar.OptionSetElapsedTime(false),
		progressbar.OptionSetPredictTime(false),
		progressbar.OptionSetRenderBlankState(true),
		progressbar.OptionClearOnFinish(),
	}
	if total < 0 {
		// The spinner and its surrounding spaces use four cells.
		if available <= 4 {
			return
		}
		stage = truncateLabel(stage, available-4)
	} else {
		// Reserve space for the percentage, brackets and padding.
		width := available - 10 - uniseg.StringWidth(stage)
		countWidth := len(fmt.Sprintf("(%d/%d)", total, total))
		if width >= countWidth+4 {
			opts = append(opts, progressbar.OptionShowCount())
			width -= countWidth
		}
		if width < 4 {
			width += uniseg.StringWidth(stage)
			stage = ""
		}
		if width < 1 {
			return
		}
		// Avoid taking the bar's locks for every point in a large track.
		p.step = max(1, total/100)
		opts = append(opts,
			progressbar.OptionSetWidth(min(20, width)),
			progressbar.OptionThrottle(16*time.Millisecond),
			progressbar.OptionSetTheme(progressbar.Theme{Saucer: "█", SaucerPadding: "░", BarStart: "[", BarEnd: "]"}))
	}
	opts = append(opts, progressbar.OptionSetDescription(stage))
	p.bar = progressbar.NewOptions(total, opts...)
}

func (p *progress) update(n int) {
	if p.bar != nil && n%p.step == 0 {
		_ = p.bar.Set(n)
	}
}

func (p *progress) finish(mark, label string) {
	if p.bar != nil {
		_ = p.bar.Finish()
		p.bar = nil
	}
	// Progress output is best effort and must not change the conversion result.
	_, _ = fmt.Fprintln(p.out, mark, TerminalText(label))
}

func pointsLabel(total int) string {
	if total == 1 {
		return "Converting 1 point"
	}
	return message.NewPrinter(language.English).Sprintf("Converting %d points", total)
}
