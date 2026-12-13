package handlers

import "testing"

func TestCreatorFeatureGuidesExistForEveryReadOnlyFeature(t *testing.T) {
	for _, feature := range []string{"stats", "security", "server", "audit"} {
		t.Run(feature, func(t *testing.T) {
			message, ok := creatorFeatureGuide(feature)
			if !ok || message == "" {
				t.Fatalf("guide for %q is missing", feature)
			}
		})
	}
}

func TestOwnerSectionGuidesHaveCommands(t *testing.T) {
	for _, section := range []string{"admins", "special", "members"} {
		t.Run(section, func(t *testing.T) {
			title, description, commands, ok := ownerSectionGuideData(section)
			if !ok || title == "" || description == "" || len(commands) == 0 {
				t.Fatalf("guide for %q is incomplete", section)
			}
		})
	}
}

func TestUnknownOwnerSectionGuideIsRejected(t *testing.T) {
	if _, _, _, ok := ownerSectionGuideData("unknown"); ok {
		t.Fatal("unknown section must not return a guide")
	}
}
