package commands

import (
	"caipirinha/internal/storage"
	"path/filepath"
	"testing"
)

func TestWordDeckNoRepeat1000AndPersistence(t *testing.T) {
	words := loadGameWords()
	if len(words) != 1000 {
		t.Fatalf("expected 1000 words, got %d", len(words))
	}

	dbPath := filepath.Join(t.TempDir(), "test_words.db")
	db, err := storage.New(dbPath)
	if err != nil {
		t.Fatalf("failed to init storage: %v", err)
	}
	defer db.Close()

	deckKey := "120363000000000000@g.us|anagrama"
	seen := make(map[string]bool, len(words))

	// Draw first 500 words
	for i := 1; i <= 500; i++ {
		w, pos, total := getRandomWordNoRepeatForDeck(db, deckKey)
		if total != 1000 || pos != i {
			t.Fatalf("expected pos %d/1000, got %d/%d", i, pos, total)
		}
		if seen[w.Original] {
			t.Fatalf("duplicate word %q at draw %d", w.Original, i)
		}
		seen[w.Original] = true
	}

	// Simulate bot restart by clearing in-memory cache
	wordDecksMu.Lock()
	delete(wordDecks, deckKey)
	wordDecksMu.Unlock()

	// Draw remaining 500 words — must not repeat any of the first 500
	for i := 501; i <= 1000; i++ {
		w, pos, total := getRandomWordNoRepeatForDeck(db, deckKey)
		if total != 1000 || pos != i {
			t.Fatalf("after restart expected pos %d/1000, got %d/%d", i, pos, total)
		}
		if seen[w.Original] {
			t.Fatalf("duplicate word %q after restart at draw %d", w.Original, i)
		}
		seen[w.Original] = true
	}

	if len(seen) != 1000 {
		t.Fatalf("expected 1000 unique words, got %d", len(seen))
	}

	// 1001st draw should reshuffle cleanly and start at #1/1000
	w, pos, total := getRandomWordNoRepeatForDeck(db, deckKey)
	if pos != 1 || total != 1000 || w.Original == "" {
		t.Fatalf("expected reshuffle to 1/1000, got %d/%d (%q)", pos, total, w.Original)
	}
}
