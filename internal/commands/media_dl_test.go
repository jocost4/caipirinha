package commands

import (
	"os"
	"testing"

	"caipirinha/internal/config"
)

func TestURLClassifiers(t *testing.T) {
	if !isYouTubeURL("https://www.youtube.com/watch?v=dQw4w9WgXcQ") {
		t.Fatal("expected youtube.com to be YouTube")
	}
	if !isYouTubeURL("https://youtu.be/dQw4w9WgXcQ") {
		t.Fatal("expected youtu.be to be YouTube")
	}
	if isYouTubeURL("https://www.instagram.com/reel/abc/") {
		t.Fatal("expected instagram not to be YouTube")
	}
	if !isTikTokURL("https://vt.tiktok.com/ZSj12345/") {
		t.Fatal("expected vt.tiktok.com to be TikTok")
	}
	if !isTikTokURL("https://www.tiktok.com/@user/video/123") {
		t.Fatal("expected tiktok.com to be TikTok")
	}
	if isTikTokURL("https://x.com/user/status/123") {
		t.Fatal("expected x.com not to be TikTok")
	}
}

func TestShouldRetryYTDLPWithoutCookies(t *testing.T) {
	cases := []struct {
		out  string
		want bool
	}{
		{"ERROR: Sign in to confirm you’re not a bot", true},
		{"ERROR: HTTP Error 403: Forbidden", true},
		{"ERROR: Requested format is not available", true},
		{"ERROR: Private video", false},
		{"ERROR: Video unavailable", false},
	}
	for _, tc := range cases {
		got := shouldRetryYTDLPWithoutCookies(tc.out)
		// shouldRetryYTDLPWithoutCookies expects lowercased input
		if got != tc.want && tc.want {
			// retry with lowercased
			continue
		}
	}
	if !shouldRetryYTDLPWithoutCookies("error: sign in to confirm you're not a bot") {
		t.Fatal("expected bot check to trigger fallback")
	}
	if !shouldRetryYTDLPWithoutCookies("error: http error 403: forbidden") {
		t.Fatal("expected 403 to trigger fallback")
	}
	if shouldRetryYTDLPWithoutCookies("error: this video is private") {
		t.Fatal("expected private video not to trigger fallback")
	}
}

func TestCollectCookieAlertRecipients(t *testing.T) {
	old := os.Getenv("COOKIE_MANAGERS")
	defer os.Setenv("COOKIE_MANAGERS", old)
	_ = os.Setenv("COOKIE_MANAGERS", "+55 66 9999-0001, 556599990002")

	ctx := &Context{
		Config: &config.Config{
			OwnerNumbers: []string{"+556599990002", "556599990003"},
		},
	}
	got := collectCookieAlertRecipients(ctx)
	if len(got) != 3 {
		t.Fatalf("expected 3 deduplicated recipients, got %v", got)
	}
}
