package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rivo/uniseg"
)

func TestProgress(t *testing.T) {
	for _, tc := range []struct{ name, data, failure string }{
		{"success", singlePointJSON(1), ""},
		{"invalid", "[", "Reading"},
		{"altitude", `[{"al":"bad"}]`, "Converting"},
		{"directory", singlePointJSON(1), "Writing"},
		{"path", singlePointJSON(1), "Writing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "input.json")
			output := filepath.Join(dir, "track.gpx")
			if tc.name == "directory" {
				output = dir
			}
			if tc.name == "path" {
				output = "bad..path"
			}
			if err := os.WriteFile(input, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			c := New(&Config{Stdout: &stdout, Stderr: &stderr})
			c.interactive = true
			err := c.Run(input, output, "", "", 0)
			got := stderr.String()
			if stdout.Len() != 0 {
				t.Fatalf("unexpected stdout %q", stdout.String())
			}
			if tc.failure != "" {
				if err == nil || !strings.Contains(got, "✗ "+tc.failure) || strings.Contains(got, "Done in") {
					t.Fatalf("error %v, output %q", err, got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"✓ Reading " + input + " (", "✓ Converting 1 point\n", "✓ Writing " + output + " (", "Done in", "%"} {
				if !strings.Contains(got, want) {
					t.Errorf("missing %q in %q", want, got)
				}
			}
		})
	}
}

func TestRedirectedProgress(t *testing.T) {
	var stdout, stderr bytes.Buffer
	output := filepath.Join(t.TempDir(), "out.gpx")
	if err := New(&Config{Stdout: &stdout, Stderr: &stderr}).Run("testdata/input/single_point.json", output, "", "", 0); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "Successfully converted 1 points to GPX: "+output+"\n" || stderr.Len() != 0 {
		t.Fatalf("stdout %q stderr %q", stdout.String(), stderr.String())
	}
	if got := fileSize(output + ".missing"); got != "" {
		t.Fatalf("unexpected size %q", got)
	}
}

func TestPointsLabel(t *testing.T) {
	if got := pointsLabel(12500); got != "Converting 12,500 points" {
		t.Fatalf("unexpected label %q", got)
	}
}

func TestProgressWidth(t *testing.T) {
	for _, width := range []int{4, 16, 24, 32, 48, 80} {
		for _, total := range []int{-1, 12500} {
			var out bytes.Buffer
			p := progress{out: &out, columns: width}
			label := "Converting"
			if total < 0 {
				label = "Reading " + strings.Repeat("東京🌍", 20) + ".json"
			}
			p.start(label, total)
			if total > 0 {
				p.update(6250)
			}
			p.finish("✓", label)
			for _, frame := range strings.Split(strings.Split(out.String(), "✓")[0], "\r") {
				if uniseg.StringWidth(frame) >= width {
					t.Errorf("width %d: %q", width, frame)
				}
			}
			if !strings.Contains(out.String(), "✓ "+label+"\n") {
				t.Errorf("summary truncated: %q", out.String())
			}
			if width >= 32 && total < 0 && !strings.Contains(out.String(), "…") {
				t.Error("missing ellipsis")
			}
			if width >= 32 && total > 0 && !strings.Contains(out.String(), "%") {
				t.Error("missing percentage")
			}
		}
	}
}

func TestProgressControlCharacters(t *testing.T) {
	var out bytes.Buffer
	p := progress{out: &out}
	label := "Reading 東京\n\x1b[31m\t.json"
	p.start(label, -1)
	p.finish("✓", label)
	if strings.Count(out.String(), `東京\n\x1b[31m\t.json`) != 2 || strings.ContainsAny(out.String(), "\x1b\t") {
		t.Fatalf("unsafe output %q", out.String())
	}
}
