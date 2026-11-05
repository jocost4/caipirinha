package cobalt

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"caipirinha/internal/storage"
)

func setupTestDB(t *testing.T) *storage.DB {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_cobalt_client.db")
	db, err := storage.New(dbPath)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.Remove(dbPath)
	})
	return db
}

func TestCobaltClientDownloadSuccess(t *testing.T) {
	db := setupTestDB(t)

	mediaPayload := []byte("mock-mp4-video-stream-content")

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/media.mp4" {
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mediaPayload)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		res := CobaltResponse{
			Status: "tunnel",
			URL:    "http://" + r.Host + "/media.mp4",
		}
		_ = json.NewEncoder(w).Encode(res)
	}))
	defer ts.Close()

	_ = db.AddCobaltInstance(ts.URL)
	_ = db.RecordCobaltResult(ts.URL, true, 20)

	client := NewClient(db)
	client.defaultURL = ts.URL
	data, mime, err := client.DownloadMedia(context.Background(), "https://www.youtube.com/watch?v=mock123", false)
	if err != nil {
		t.Fatalf("expected success, got error: %v", err)
	}
	if string(data) != string(mediaPayload) {
		t.Errorf("expected payload %s, got %s", string(mediaPayload), string(data))
	}
	if mime != "video/mp4" {
		t.Errorf("expected video/mp4, got %s", mime)
	}

	best, err := db.GetBestCobaltInstances(1)
	if err != nil || len(best) == 0 {
		t.Fatalf("failed to get best instances: %v", err)
	}
	if best[0].URL != ts.URL {
		t.Errorf("expected %s as top instance, got %s", ts.URL, best[0].URL)
	}
	if best[0].SuccessCount < 1 {
		t.Errorf("expected at least 1 success count, got %d", best[0].SuccessCount)
	}
}

func TestCobaltClientPing(t *testing.T) {
	db := setupTestDB(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	client := NewClient(db)
	latency, err := client.PingInstance(context.Background(), ts.URL)
	if err != nil {
		t.Fatalf("PingInstance failed: %v", err)
	}
	if latency < 0 {
		t.Errorf("invalid latency: %d", latency)
	}
}

func TestCleanMediaURL(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "www.instagram.com/reel/DfSMLcsB_T2",
			expected: "https://www.instagram.com/reel/DfSMLcsB_T2",
		},
		{
			input:    "@url:`https://youtu.be/J6WB1ujI98g`",
			expected: "https://youtu.be/J6WB1ujI98g",
		},
		{
			input:    "`https://instagram.com/p/12345/`",
			expected: "https://instagram.com/p/12345/",
		},
		{
			input:    "https://vt.tiktok.com/ZSj12345/",
			expected: "https://vt.tiktok.com/ZSj12345/",
		},
		{
			input:    "youtu.be/J6WB1ujI98g",
			expected: "https://youtu.be/J6WB1ujI98g",
		},
		{
			input:    "Alok Hear Me Now",
			expected: "Alok Hear Me Now",
		},
		{
			input:    "https://www.instagram.com/reel/DfTUbiXg96O/?srtk=MXc2OGNscG4zM2tpcQ==",
			expected: "https://www.instagram.com/reel/DfTUbiXg96O/",
		},
		{
			input:    "https://youtu.be/J6WB1ujI98g?si=abcd1234",
			expected: "https://youtu.be/J6WB1ujI98g",
		},
		{
			input:    "https://www.youtube.com/watch?v=J6WB1ujI98g&si=abcd1234&feature=share",
			expected: "https://www.youtube.com/watch?v=J6WB1ujI98g",
		},
		{
			input:    "@url:`https://x.com/jjulinhadiva/status/2118029205728637432?a=ejR7DWSlHgNefvP31zY&s=46`",
			expected: "https://x.com/jjulinhadiva/status/2118029205728637432",
		},
		{
			input:    "@url: `https://twitter.com/user/status/12345`",
			expected: "https://twitter.com/user/status/12345",
		},
		{
			input:    "@link: https://x.com/user/status/12345",
			expected: "https://x.com/user/status/12345",
		},
		{
			input:    "url: https://x.com/user/status/12345",
			expected: "https://x.com/user/status/12345",
		},
		{
			input:    "https://x.com/user/status/12345.",
			expected: "https://x.com/user/status/12345",
		},
	}

	for _, tc := range tests {
		got := CleanMediaURL(tc.input)
		if got != tc.expected {
			t.Errorf("CleanMediaURL(%q) = %q; want %q", tc.input, got, tc.expected)
		}
	}
}
