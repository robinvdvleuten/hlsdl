package main

import (
	"slices"
	"testing"
	"time"
)

func TestParseProbe(t *testing.T) {
	tests := []struct {
		name         string
		json         string
		wantMappings []int
		wantDuration time.Duration
	}{
		{
			name: "highest bitrate video with audio from its program",
			json: `{
				"streams": [
					{"index": 0, "codec_type": "video", "bit_rate": "500000", "width": 640, "height": 360},
					{"index": 1, "codec_type": "audio"},
					{"index": 2, "codec_type": "video", "bit_rate": "1500000", "width": 1280, "height": 720, "duration": "12.5"},
					{"index": 3, "codec_type": "video", "bit_rate": "1000000", "width": 1920, "height": 1080},
					{"index": 4, "codec_type": "audio", "duration": "30"}
				],
				"programs": [
					{"streams": [{"index": 0, "codec_type": "video"}, {"index": 1, "codec_type": "audio"}]},
					{"streams": [{"index": 2, "codec_type": "video"}, {"index": 4, "codec_type": "audio"}]}
				],
				"format": {"duration": "40"}
			}`,
			wantMappings: []int{2, 4},
			wantDuration: 12500 * time.Millisecond,
		},
		{
			name: "resolution breaks a bitrate tie, first audio without programs",
			json: `{
				"streams": [
					{"index": 0, "codec_type": "audio"},
					{"index": 4, "codec_type": "video", "width": 640, "height": 360},
					{"index": 2, "codec_type": "video", "width": 1920, "height": 1080}
				],
				"format": {"duration": "N/A"}
			}`,
			wantMappings: []int{2, 0},
		},
		{
			name:         "audio only falls back to longest stream duration",
			json:         `{"streams": [{"index": 0, "codec_type": "audio", "duration": "10"}, {"index": 1, "codec_type": "audio", "duration": "11"}], "format": {"duration": "20"}}`,
			wantDuration: 11 * time.Second,
		},
		{
			name:         "format duration when streams have none",
			json:         `{"streams": [{"index": 0, "codec_type": "video"}], "format": {"duration": "20"}}`,
			wantMappings: []int{0},
			wantDuration: 20 * time.Second,
		},
		{
			name: "invalid json",
			json: `not json`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseProbe([]byte(tt.json))
			if !slices.Equal(got.mappings, tt.wantMappings) {
				t.Errorf("mappings = %v, want %v", got.mappings, tt.wantMappings)
			}
			if got.duration != tt.wantDuration {
				t.Errorf("duration = %s, want %s", got.duration, tt.wantDuration)
			}
		})
	}
}
