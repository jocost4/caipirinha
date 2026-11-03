package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func setupTestDB(t *testing.T) *DB {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_cobalt.db")
	db, err := New(dbPath)
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		_ = os.Remove(dbPath)
	})
	return db
}

func TestCobaltPoolOperations(t *testing.T) {
	db := setupTestDB(t)

	// Initial instances should be seeded
	instances, err := db.ListCobaltInstances()
	if err != nil {
		t.Fatalf("ListCobaltInstances failed: %v", err)
	}
	if len(instances) == 0 {
		t.Fatalf("expected seeded default instances, got 0")
	}

	// Add custom instance
	customURL := "https://test.cobalt.local"
	if err := db.AddCobaltInstance(customURL); err != nil {
		t.Fatalf("AddCobaltInstance failed: %v", err)
	}

	// Record success and latency
	if err := db.RecordCobaltResult(customURL, true, 80); err != nil {
		t.Fatalf("RecordCobaltResult success failed: %v", err)
	}

	// It should now rank top
	best, err := db.GetBestCobaltInstances(1)
	if err != nil || len(best) == 0 {
		t.Fatalf("GetBestCobaltInstances failed: %v", err)
	}
	if best[0].URL != customURL {
		t.Errorf("expected %s as top instance, got %s", customURL, best[0].URL)
	}

	// Simulate 3 failures to trigger circuit breaker (quarantine)
	_ = db.RecordCobaltResult(customURL, false, 500)
	_ = db.RecordCobaltResult(customURL, false, 500)
	_ = db.RecordCobaltResult(customURL, false, 500)

	bestAfterFails, err := db.GetBestCobaltInstances(5)
	if err != nil {
		t.Fatalf("GetBestCobaltInstances after fails error: %v", err)
	}
	for _, b := range bestAfterFails {
		if b.URL == customURL {
			t.Errorf("instance %s should be in quarantine and excluded from active best pool", customURL)
		}
	}

	// Delete instance
	if err := db.DeleteCobaltInstance(customURL); err != nil {
		t.Fatalf("DeleteCobaltInstance failed: %v", err)
	}
}
