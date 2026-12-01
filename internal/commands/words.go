package commands

import (
	"caipirinha/internal/storage"
	_ "embed"
	"encoding/json"
	"math/rand"
	"strings"
	"sync"
)

//go:embed data/words_1000.json
var wordsJSONBytes []byte

type rawWordJSON struct {
	Word string `json:"word"`
	Clue string `json:"clue"`
}

var (
	gameWordsOnce sync.Once
	gameWords     []WordItem
)

func loadGameWords() []WordItem {
	gameWordsOnce.Do(func() {
		var raw []rawWordJSON
		if err := json.Unmarshal(wordsJSONBytes, &raw); err == nil && len(raw) > 0 {
			seen := make(map[string]bool, len(raw))
			words := make([]WordItem, 0, len(raw))
			for _, r := range raw {
				w := strings.ToUpper(strings.TrimSpace(r.Word))
				c := strings.TrimSpace(r.Clue)
				if w == "" || seen[w] {
					continue
				}
				seen[w] = true
				words = append(words, WordItem{Original: w, Clue: c})
			}
			gameWords = words
		}
		// Fallback safety net in case embed is ever empty
		if len(gameWords) == 0 {
			gameWords = []WordItem{
				{Original: "CAIPIRINHA", Clue: "Bebida / Drinque tipico brasileiro"},
				{Original: "CHURRASCO", Clue: "Comida / Carnes assadas na brasa"},
			}
		}
	})
	return gameWords
}

type WordDeck struct {
	order []int
	index int
}

var (
	wordDecksMu sync.Mutex
	wordDecks   = make(map[string]*WordDeck)
)

// getRandomWordNoRepeatForDeck draws the next word from a shuffled, non-repeating
// deck scoped to deckKey (e.g. groupJID|anagrama) and persisted in SQLite.
// No word repeats until every single word in the 1000-word bank has been drawn.
func getRandomWordNoRepeatForDeck(store *storage.DB, deckKey string) (WordItem, int, int) {
	words := loadGameWords()
	n := len(words)

	wordDecksMu.Lock()
	defer wordDecksMu.Unlock()

	deck, ok := wordDecks[deckKey]
	if !ok {
		deck = &WordDeck{}
		// Try restoring from SQLite so restarts never reset progress
		if store != nil {
			if orderJSON, idx, total, found := store.GetWordDeck(deckKey); found && total == n {
				var parsed []int
				if err := json.Unmarshal([]byte(orderJSON), &parsed); err == nil && len(parsed) == n {
					deck.order = parsed
					deck.index = idx
				}
			}
		}
		wordDecks[deckKey] = deck
	}

	if len(deck.order) != n || deck.index < 0 || deck.index >= n {
		deck.order = rand.Perm(n)
		deck.index = 0
	}

	item := words[deck.order[deck.index]]
	deck.index++
	pos := deck.index

	if store != nil {
		if b, err := json.Marshal(deck.order); err == nil {
			_ = store.SaveWordDeck(deckKey, string(b), deck.index, n)
		}
	}

	return item, pos, n
}

// getRandomWordNoRepeat keeps backwards compatibility for callers without a group/storage key
func getRandomWordNoRepeat() WordItem {
	item, _, _ := getRandomWordNoRepeatForDeck(nil, "global")
	return item
}
