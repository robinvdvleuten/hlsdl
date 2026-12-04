package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFFmpegArgs(t *testing.T) {
	quiet := strings.Join(ffmpegArgs("https://example.com/playlist.m3u8", "out.mp4", false, false, nil), " ")
	for _, want := range []string{"-n", "-progress pipe:1", "-i https://example.com/playlist.m3u8"} {
		if !strings.Contains(quiet, want) {
			t.Errorf("args %q missing %q", quiet, want)
		}
	}
	if strings.Contains(quiet, "-map") {
		t.Errorf("args %q map streams without mappings", quiet)
	}

	verbose := strings.Join(ffmpegArgs("https://example.com/playlist.m3u8", "out.mp4", true, true, []int{2, 5}), " ")
	for _, want := range []string{"-y", "-map 0:2 -map 0:5"} {
		if !strings.Contains(verbose, want) {
			t.Errorf("args %q missing %q", verbose, want)
		}
	}
	if strings.Contains(verbose, "-progress") {
		t.Errorf("verbose args %q should leave stdout to ffmpeg", verbose)
	}

	if args := ffmpegArgs("u", "out.mp4", false, false, nil); args[len(args)-1] != "out.mp4" {
		t.Errorf("output must be the last argument, got %q", args)
	}
}

func TestScanProgress(t *testing.T) {
	// Two blocks as printed by `ffmpeg -progress pipe:1`.
	input := strings.NewReader(strings.Join([]string{
		"frame=40", "out_time_us=N/A", "out_time_ms=N/A", "out_time=N/A", "speed=N/A", "progress=continue",
		"frame=100", "out_time_us=4040278", "out_time_ms=4040278", "out_time=00:00:04.040278", "speed=3.0x", "progress=end",
	}, "\n"))

	var updates []progressUpdate
	if err := scanProgress(input, func(update progressUpdate) {
		updates = append(updates, update)
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []progressUpdate{
		{processed: 0, speed: "N/A"},
		{processed: 4040278 * time.Microsecond, speed: "3.0x"},
	}
	if !slices.Equal(updates, want) {
		t.Fatalf("updates = %+v, want %+v", updates, want)
	}
}
