package main

import "testing"

func TestGroupLockCommandAliasesSharePanelSetting(t *testing.T) {
	for _, item := range groupLockCommands {
		for _, alias := range item.Persian {
			key, label, enabled, matched := parseGroupLockCommand("قفل " + alias)
			if !matched || !enabled || key != item.Key || label != item.Label {
				t.Errorf("Persian lock alias %q = (%q, %q, %v, %v), want (%q, %q, true, true)", alias, key, label, enabled, matched, item.Key, item.Label)
			}
			key, label, enabled, matched = parseGroupLockCommand("بازکردن " + alias)
			if !matched || enabled || key != item.Key || label != item.Label {
				t.Errorf("Persian unlock alias %q = (%q, %q, %v, %v), want (%q, %q, false, true)", alias, key, label, enabled, matched, item.Key, item.Label)
			}
		}
		for _, alias := range item.English {
			key, label, enabled, matched := parseGroupLockCommand("Lock " + alias)
			if !matched || !enabled || key != item.Key || label != item.Label {
				t.Errorf("English lock alias %q = (%q, %q, %v, %v), want (%q, %q, true, true)", alias, key, label, enabled, matched, item.Key, item.Label)
			}
			key, label, enabled, matched = parseGroupLockCommand("Unlock " + alias)
			if !matched || enabled || key != item.Key || label != item.Label {
				t.Errorf("English unlock alias %q = (%q, %q, %v, %v), want (%q, %q, false, true)", alias, key, label, enabled, matched, item.Key, item.Label)
			}
		}
	}
}

func TestPublicCommandsLockIsNotConnected(t *testing.T) {
	for _, command := range []string{
		"قفل دستورات عمومی",
		"بازکردن دستورات عمومی",
		"Lock Cmd",
		"Unlock Cmd",
	} {
		if _, _, _, matched := parseGroupLockCommand(command); matched {
			t.Errorf("public/general command %q must remain outside the group lock command catalog", command)
		}
	}
}

func TestGroupLockLanguageAndPinDetectors(t *testing.T) {
	if !containsEnglishLetters("English") || containsEnglishLetters("فارسی") {
		t.Fatal("English letter detection failed")
	}
	if !containsPersianLetters("فارسی") || containsPersianLetters("English") {
		t.Fatal("Persian letter detection failed")
	}
	for _, command := range []string{"سنجاق", "سنجاق ۱۲۳", "/pin", "pin@WolfSecurity"} {
		if !isPinCommand(command) {
			t.Errorf("expected pin command %q to match", command)
		}
	}
	for _, text := range []string{"من سنجاق را دیدم", "این یک پیام عادی است"} {
		if isPinCommand(text) {
			t.Errorf("ordinary text %q must not match the pin command lock", text)
		}
	}
}
