package commands

import (
	"fmt"
	"strings"
)

// UI Helpers for standardized WhatsApp formatting

func UICardHeader(title, subtitle string) string {
	if subtitle != "" {
		return fmt.Sprintf("╭── %s ──╮\n│  _%s_\n╰──────────────────────────╯\n\n", title, subtitle)
	}
	return fmt.Sprintf("╭── %s ──╮\n╰──────────────────────────╯\n\n", title)
}

func UIDivider() string {
	return "\n────────────────────────────\n"
}

func UIProgressBar(percent int, length int) string {
	if percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	filled := (percent * length) / 100
	if filled > length {
		filled = length
	}
	empty := length - filled
	return strings.Repeat("█", filled) + strings.Repeat("░", empty)
}
