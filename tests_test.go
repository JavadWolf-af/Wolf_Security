package main

import (
	tele "gopkg.in/telebot.v4"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

// ---- creator_feature_guides_test.go ----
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

