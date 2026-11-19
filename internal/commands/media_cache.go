package commands

import (
	"sync"

	"go.mau.fi/whatsmeow")

var (
	mediaCacheMu    sync.RWMutex
	mediaCache      = make(map[string]whatsmeow.DownloadableMessage)
	mediaCacheOrder []string
	maxMediaCache   = 500
)

// CacheMedia stores a downloadable media message by its message/stanza ID
func CacheMedia(id string, msg whatsmeow.DownloadableMessage) {
	if id == "" || msg == nil || len(msg.GetDirectPath()) == 0 {
		return
	}
	mediaCacheMu.Lock()
	defer mediaCacheMu.Unlock()

	if _, exists := mediaCache[id]; !exists {
		if len(mediaCacheOrder) >= maxMediaCache {
			oldest := mediaCacheOrder[0]
			mediaCacheOrder = mediaCacheOrder[1:]
			delete(mediaCache, oldest)
		}
		mediaCacheOrder = append(mediaCacheOrder, id)
	}
	mediaCache[id] = msg
}

// GetCachedMedia retrieves a cached downloadable media message by message/stanza ID
func GetCachedMedia(id string) (whatsmeow.DownloadableMessage, bool) {
	if id == "" {
		return nil, false
	}
	mediaCacheMu.RLock()
	defer mediaCacheMu.RUnlock()
	msg, ok := mediaCache[id]
	return msg, ok
}
