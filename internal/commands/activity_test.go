package commands

import (
	"testing"
	"time"

	"caipirinha/internal/storage"

	"go.mau.fi/whatsmeow/types"
)

func TestGetParticipantActivity(t *testing.T) {
	phoneJID := types.NewJID("5511999999999", types.DefaultUserServer)
	lidJID := types.NewJID("123456789012345", "lid")

	participant := types.GroupParticipant{
		JID:         phoneJID,
		PhoneNumber: phoneJID,
		LID:         lidJID,
	}

	activities := map[string]*storage.MemberActivity{
		"123456789012345@lid": {
			GroupJID:      "12345@g.us",
			UserJID:       "123456789012345@lid",
			MessageCount:  42,
			LastMessageAt: time.Now().Add(-2 * time.Hour),
		},
	}

	// Should resolve activity even when stored strictly under LID
	act := getParticipantActivity(participant, activities, nil)
	if act == nil {
		t.Fatalf("expected activity to be found via LID mapping, got nil")
	}
	if act.MessageCount != 42 {
		t.Errorf("expected message count 42, got %d", act.MessageCount)
	}

	// Should merge when activity exists under both Phone and LID
	activities["5511999999999@s.whatsapp.net"] = &storage.MemberActivity{
		GroupJID:      "12345@g.us",
		UserJID:       "5511999999999@s.whatsapp.net",
		MessageCount:  8,
		LastMessageAt: time.Now().Add(-1 * time.Hour),
	}

	actMerged := getParticipantActivity(participant, activities, nil)
	if actMerged == nil {
		t.Fatalf("expected merged activity, got nil")
	}
	if actMerged.MessageCount != 50 {
		t.Errorf("expected merged count 50 (42+8), got %d", actMerged.MessageCount)
	}

	// Should NOT double-count when GetGroupActivities indexes the same pointer under full JID and bare user
	sharedAct := &storage.MemberActivity{
		GroupJID:      "12345@g.us",
		UserJID:       "5511999999999@s.whatsapp.net",
		MessageCount:  100,
		LastMessageAt: time.Now(),
	}
	aliasMap := map[string]*storage.MemberActivity{
		"5511999999999@s.whatsapp.net": sharedAct,
		"5511999999999":                sharedAct,
	}
	actNoDouble := getParticipantActivity(participant, aliasMap, nil)
	if actNoDouble == nil || actNoDouble.MessageCount != 100 {
		t.Fatalf("expected 100 (no double-count), got %+v", actNoDouble)
	}
}
