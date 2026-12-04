package main

import (
	"strings"
	"testing"
	"time"
)

func TestFormatDuration(t *testing.T) {
	got := formatDuration(90*time.Minute + 3*time.Second)
	if got != "01:30:03" {
		t.Fatalf("formatDuration = %q, want 01:30:03", got)
	}
}

func TestProgressViewClampsPercent(t *testing.T) {
	model := newProgressModel(10 * time.Second)
	updated, _ := model.Update(progressUpdate{processed: 12 * time.Second, speed: "2x"})

	view := updated.View()
	if !strings.Contains(view, "100%") || !strings.Contains(view, "speed 2x") {
		t.Fatalf("view = %q, want 100%% and speed 2x", view)
	}
}
