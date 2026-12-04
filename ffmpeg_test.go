package main

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFFmpegArgs(t *testing.T) {
	tests := []struct {
		name      string
		overwrite bool
		verbose   bool
		mappings  []int
		want      []string
	}{
		{
			name: "default progress mode",
			want: []string{
				"-hide_banner", "-n", "-loglevel", "error", "-progress", "pipe:1", "-stats_period", "1",
				"-i", "https://example.com/playlist.m3u8",
				"-c", "copy", "-bsf:a", "aac_adtstoasc", "out.mp4",
			},
		},
		{
			name:      "overwrite verbose with mappings",
			overwrite: true,
			verbose:   true,
			mappings:  []int{2, 5},
			want: []string{
				"-hide_banner", "-y",
				"-i", "https://example.com/playlist.m3u8",
				"-map", "0:2", "-map", "0:5",
				"-c", "copy", "-bsf:a", "aac_adtstoasc", "out.mp4",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ffmpegArgs("https://example.com/playlist.m3u8", "out.mp4", tt.overwrite, tt.verbose, tt.mappings)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("args = %#v, want %#v", got, tt.want)
			}
		})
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
