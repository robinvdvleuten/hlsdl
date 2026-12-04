package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeFFmpeg leaves only an ffmpeg running script on PATH, so ffprobe is missing.
func fakeFFmpeg(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("fake ffmpeg is a shell script")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestRunInput(t *testing.T) {
	fakeFFmpeg(t, "exit 0")
	dir := t.TempDir()

	tests := []struct {
		name    string
		input   string
		output  string
		wantErr string
	}{
		{name: "http URL without ffprobe", input: "http://example.com/show/SEG.m3u8", output: filepath.Join(dir, "show.mp4")},
		{name: "other scheme", input: "ftp://example.com/show/SEG.m3u8", wantErr: "http or https"},
		{name: "drive letter is a file path", input: `C:\downloads.txt`, wantErr: "could not open input file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cli := CLI{Input: tt.input, Output: tt.output, OutputDir: dir, Quiet: true}
			err := cli.Run(context.Background(), io.Discard, io.Discard)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestRunBatchStopsAtTimeout(t *testing.T) {
	fakeFFmpeg(t, "exec /bin/sleep 5")
	dir := t.TempDir()
	input := filepath.Join(dir, "downloads.txt")
	if err := os.WriteFile(input, []byte("https://example.com/a/SEG.m3u8\nhttps://example.com/b/SEG.m3u8\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var stderr strings.Builder
	cli := CLI{Input: input, OutputDir: dir, Quiet: true, Timeout: 200 * time.Millisecond}
	if err := cli.Run(context.Background(), io.Discard, &stderr); err == nil {
		t.Fatal("expected error")
	}

	for _, want := range []string{
		"- https://example.com/a/SEG.m3u8: download timed out",
		"- https://example.com/b/SEG.m3u8: not run",
		"completed 0/2 downloads",
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want substring %q", stderr.String(), want)
		}
	}
}

func TestParseHTTPURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "http", raw: "http://example.com/playlist.m3u8"},
		{name: "https", raw: "https://example.com/playlist.m3u8"},
		{name: "ftp", raw: "ftp://example.com/playlist.m3u8", wantErr: true},
		{name: "not a url", raw: "playlist.m3u8", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseHTTPURL(tt.raw)
			if tt.wantErr && err == nil {
				t.Fatal("expected error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateOutput(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "existing.mp4")
	if err := os.WriteFile(existing, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		output    string
		overwrite bool
		wantErr   string
	}{
		{name: "mp4", output: filepath.Join(dir, "new.mp4")},
		{name: "uppercase extension", output: filepath.Join(dir, "new.MP4")},
		{name: "wrong extension", output: filepath.Join(dir, "new.mov"), wantErr: ".mp4"},
		{name: "existing without overwrite", output: existing, wantErr: "already exists"},
		{name: "existing with overwrite", output: existing, overwrite: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateOutput(tt.output, tt.overwrite)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestDeriveOutputPath(t *testing.T) {
	tests := []struct {
		name   string
		rawURL string
		want   string
	}{
		{name: "generic playlist uses parent", rawURL: "https://example.com/show/episode-01/SEG.m3u8", want: "episode-01.mp4"},
		{name: "playlist filename", rawURL: "https://example.com/show/episode-02.m3u8", want: "episode-02.mp4"},
		{name: "unsafe characters sanitized", rawURL: "https://example.com/show/episode:03/SEG.m3u8", want: "episode-03.mp4"},
		{name: "only generic names", rawURL: "https://example.com/master.m3u8", want: "download.mp4"},
		{name: "fragment ignored", rawURL: "https://example.com/show/index.m3u8#t=10", want: "show.mp4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parsed, err := parseHTTPURL(tt.rawURL)
			if err != nil {
				t.Fatal(err)
			}
			got := deriveOutputPath(parsed.Path, "out", map[string]bool{})
			if want := filepath.Join("out", tt.want); got != want {
				t.Fatalf("output = %q, want %q", got, want)
			}
		})
	}
}

func TestBatchJobs(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "downloads.txt")
	content := strings.Join([]string{
		"# comment",
		"",
		"https://example.com/show/episode-01/SEG.m3u8",
		"https://example.com/show/episode-02/SEG.m3u8 explicit output.mp4",
		"https://example.com/show/episode-01/SEG.m3u8?token=secret",
	}, "\n")
	if err := os.WriteFile(input, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cli := CLI{Input: input, OutputDir: dir}
	got, err := cli.batchJobs(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []downloadJob{
		{url: "https://example.com/show/episode-01/SEG.m3u8", output: filepath.Join(dir, "episode-01.mp4")},
		{url: "https://example.com/show/episode-02/SEG.m3u8", output: "explicit output.mp4"},
		{url: "https://example.com/show/episode-01/SEG.m3u8?token=secret", output: filepath.Join(dir, "episode-01-2.mp4")},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("jobs = %#v, want %#v", got, want)
	}
}

func TestBatchJobsOutputCollisions(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	derived := "https://example.com/show/episode-01/SEG.m3u8"

	tests := []struct {
		name    string
		lines   []string
		want    []string
		wantErr string
	}{
		{name: "explicit reuses derived", lines: []string{derived, derived + " episode-01.mp4"}, wantErr: ":2: episode-01.mp4 is already the output"},
		{name: "explicit reuses explicit", lines: []string{derived + " a.mp4", derived + " ./a.mp4"}, wantErr: ":2: ./a.mp4 is already the output"},
		{name: "derived avoids explicit", lines: []string{derived + " episode-01.mp4", derived}, want: []string{"episode-01.mp4", filepath.Join(dir, "episode-01-2.mp4")}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := filepath.Join(dir, "downloads.txt")
			if err := os.WriteFile(input, []byte(strings.Join(tt.lines, "\n")), 0o644); err != nil {
				t.Fatal(err)
			}

			jobs, err := CLI{OutputDir: dir}.batchJobs(input)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %v, want substring %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var got []string
			for _, job := range jobs {
				got = append(got, job.output)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("outputs = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBatchJobsReportsLine(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "downloads.txt")
	if err := os.WriteFile(input, []byte("# comment\nftp://example.com/a.m3u8\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := CLI{OutputDir: dir}.batchJobs(input)
	if err == nil || !strings.Contains(err.Error(), "downloads.txt:2:") {
		t.Fatalf("error = %v, want it to name downloads.txt:2", err)
	}
}
