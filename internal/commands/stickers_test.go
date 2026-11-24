package commands

import (
	"bytes"
	"os/exec"
	"testing"
)

func TestStickersCategoryAndAliases(t *testing.T) {
	reg := NewRegistry()
	RegisterStickerCommands(reg)

	tovideo := reg.Get("tovideo")
	if tovideo == nil {
		t.Fatal("expected tovideo to be registered")
	}

	if tovideo.Category != "Figurinhas & Texto" {
		t.Errorf("expected tovideo category to be 'Figurinhas & Texto', got %s", tovideo.Category)
	}

	hasSgif := false
	for _, alias := range tovideo.Aliases {
		if alias == "sgif" {
			hasSgif = true
			break
		}
	}
	if !hasSgif {
		t.Errorf("expected sgif alias for tovideo")
	}

	// Check that .sgif lookup works in registry
	if reg.Get("sgif") == nil {
		t.Errorf("expected reg.Get('sgif') to find tovideo")
	}

	stickerCmd := reg.Get("sticker")
	if stickerCmd == nil || stickerCmd.Category != "Figurinhas & Texto" {
		t.Errorf("expected sticker in 'Figurinhas & Texto'")
	}

	saCmd := reg.Get("sa")
	if saCmd == nil || saCmd.Category != "Figurinhas & Texto" {
		t.Errorf("expected sa command registered in 'Figurinhas & Texto'")
	}
	hasS := false
	for _, a := range stickerCmd.Aliases {
		if a == "s" {
			hasS = true
			break
		}
	}
	if !hasS {
		t.Errorf("expected alias 's' for sticker")
	}

	toimg := reg.Get("toimg")
	if toimg == nil || toimg.Category != "Figurinhas & Texto" {
		t.Errorf("expected toimg in 'Figurinhas & Texto'")
	}

	roubar := reg.Get("roubar")
	if roubar == nil || roubar.Category != "Figurinhas & Texto" {
		t.Errorf("expected roubar in 'Figurinhas & Texto'")
	}
}

func TestConvertWebPToMP4AndPNG(t *testing.T) {
	// Check if convert and ffmpeg are present
	if _, err := exec.LookPath("convert"); err != nil {
		t.Skip("convert not found, skipping")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not found, skipping")
	}

	// Generate a small animated WebP with ImageMagick
	cmd := exec.Command("convert", "-size", "64x64", "xc:red", "xc:blue", "-delay", "10", "-loop", "0", "webp:-")
	animWebPBytes, err := cmd.Output()
	if err != nil || len(animWebPBytes) == 0 {
		t.Fatalf("failed to generate animated webp for test: %v", err)
	}

	// Test convertWebPToPNG
	pngBytes, err := convertWebPToPNG(animWebPBytes)
	if err != nil {
		t.Fatalf("convertWebPToPNG failed on animated webp: %v", err)
	}
	// PNG magic header: \x89PNG\r\n\x1a\n
	if !bytes.HasPrefix(pngBytes, []byte("\x89PNG")) {
		t.Errorf("expected PNG signature, got %q", pngBytes[:minInt(len(pngBytes), 8)])
	}

	// Test convertWebPToMP4
	mp4Bytes, err := convertWebPToMP4(animWebPBytes)
	if err != nil {
		t.Fatalf("convertWebPToMP4 failed on animated webp: %v", err)
	}
	if len(mp4Bytes) < 12 || !bytes.Contains(mp4Bytes[:minInt(len(mp4Bytes), 32)], []byte("ftyp")) {
		t.Errorf("expected MP4 ftyp box in output, got %q", mp4Bytes[:minInt(len(mp4Bytes), 16)])
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
