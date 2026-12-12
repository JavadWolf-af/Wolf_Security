package handlers

import "testing"

func TestCreatorFlowBackStackReturnsOneStageAtATime(t *testing.T) {
	h := &Handler{flows: make(map[int64]creatorFlow)}
	const userID int64 = 12345

	h.beginCreatorFlow(userID, flowOwnerAddTelegramID, nil, creatorMenuGroups)
	h.setCreatorFlow(userID, flowOwnerAddGroupID, map[string]string{"telegram_id": "67890"})

	current, ok := h.creatorFlowFor(userID)
	if !ok || current.Step != flowOwnerAddGroupID {
		t.Fatalf("expected group-ID stage, got %#v (ok=%v)", current, ok)
	}
	if current.Previous == nil || current.Previous.Step != flowOwnerAddTelegramID {
		t.Fatalf("expected previous Telegram-ID stage, got %#v", current.Previous)
	}

	h.restoreCreatorFlow(userID, current.Previous)
	previous, ok := h.creatorFlowFor(userID)
	if !ok || previous.Step != flowOwnerAddTelegramID {
		t.Fatalf("expected to return to Telegram-ID stage, got %#v (ok=%v)", previous, ok)
	}
	if previous.Menu != creatorMenuGroups {
		t.Fatalf("expected to preserve the groups menu, got %q", previous.Menu)
	}
	if previous.Previous != nil {
		t.Fatalf("first flow stage should return to its menu on the next Back, got %#v", previous.Previous)
	}
}

func TestCreatorFlowBackStackPreservesMultiplePreviousStages(t *testing.T) {
	h := &Handler{flows: make(map[int64]creatorFlow)}
	const userID int64 = 54321

	h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "select_old"}, creatorMenuMandatory)
	h.setCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "update", "old_id": "-100123"})
	h.setCreatorFlow(userID, flowMandatoryInvite, map[string]string{"chat_id": "-100456"})

	current, _ := h.creatorFlowFor(userID)
	if current.Step != flowMandatoryInvite {
		t.Fatalf("expected invite stage, got %q", current.Step)
	}
	h.restoreCreatorFlow(userID, current.Previous)
	previous, _ := h.creatorFlowFor(userID)
	if previous.Step != flowMandatoryChatID || previous.Values["action"] != "update" {
		t.Fatalf("first Back should return to choosing the new destination, got %#v", previous)
	}

	h.restoreCreatorFlow(userID, previous.Previous)
	first, _ := h.creatorFlowFor(userID)
	if first.Step != flowMandatoryChatID || first.Values["action"] != "select_old" {
		t.Fatalf("second Back should return to entering the old destination, got %#v", first)
	}
	if first.Menu != creatorMenuMandatory || first.Previous != nil {
		t.Fatalf("expected the original mandatory-menu context with no prior form stage, got %#v", first)
	}
}
