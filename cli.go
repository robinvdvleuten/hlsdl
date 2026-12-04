package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type CLI struct {
	Input     string        `arg:"" name:"input" help:"HTTP(S) m3u8 playlist URL or text file with one URL and optional output path per line."`
	Output    string        `arg:"" optional:"" name:"output" help:"Local .mp4 output path for single URL downloads." type:"path"`
	OutputDir string        `help:"Directory for derived output filenames." type:"path" default:"."`
	Overwrite bool          `short:"f" help:"Overwrite the output file if it already exists."`
	Quiet     bool          `short:"q" help:"Reduce console output."`
	Verbose   bool          `short:"v" help:"Show raw ffmpeg output for debugging."`
	Timeout   time.Duration `help:"Optional overall timeout, for example 30m or 1h."`
}

type downloadJob struct {
	url    string
	output string
}

func (cli CLI) Run(parent context.Context, stdout, stderr io.Writer) error {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("ffmpeg was not found on PATH")
	}

	// ffprobe is optional: without it ffmpeg picks the streams and progress has no total.
	ffprobe, _ := exec.LookPath("ffprobe")

	ctx := parent
	cancel := func() {}
	if cli.Timeout > 0 {
		ctx, cancel = context.WithTimeout(parent, cli.Timeout)
	}
	defer cancel()

	if err := validateOutputDir(cli.OutputDir); err != nil {
		return err
	}

	// Any scheme makes the input a URL, so newJob rejects non-http(s) ones;
	// one-letter schemes are Windows drive letters (C:\list.txt) and stay file paths.
	if parsed, err := url.Parse(cli.Input); err == nil && len(parsed.Scheme) > 1 {
		job, err := cli.newJob(cli.Input, cli.Output, map[string]int{})
		if err != nil {
			return err
		}
		return cli.downloadOne(ctx, ffmpeg, ffprobe, job, stdout, stderr)
	}

	if cli.Output != "" {
		return errors.New("output path is only valid for single URL downloads")
	}

	jobs, err := cli.batchJobs(cli.Input)
	if err != nil {
		return err
	}

	return cli.downloadBatch(ctx, ffmpeg, ffprobe, jobs, stdout, stderr)
}

func (cli CLI) downloadOne(ctx context.Context, ffmpeg, ffprobe string, job downloadJob, stdout, stderr io.Writer) error {
	probe := probeInput(ctx, ffprobe, job.url)

	if err := cli.runFFmpeg(ctx, ffmpeg, job, probe, stdout, stderr); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("download timed out after %s", cli.Timeout)
		}
		return err
	}

	if !cli.Quiet {
		_, _ = fmt.Fprintf(stdout, "saved %s\n", job.output)
	}

	return nil
}

func (cli CLI) downloadBatch(ctx context.Context, ffmpeg, ffprobe string, jobs []downloadJob, stdout, stderr io.Writer) error {
	var failures []string

	for index, job := range jobs {
		// --timeout limits the whole batch: once it expires, start nothing new.
		if ctx.Err() == context.DeadlineExceeded {
			for _, skipped := range jobs[index:] {
				failures = append(failures, fmt.Sprintf("- %s: not run, timed out after %s", skipped.url, cli.Timeout))
			}
			break
		}

		if !cli.Quiet {
			_, _ = fmt.Fprintf(stdout, "[%d/%d] %s\n", index+1, len(jobs), job.output)
		}

		if err := cli.downloadOne(ctx, ffmpeg, ffprobe, job, stdout, stderr); err != nil {
			failures = append(failures, fmt.Sprintf("- %s: %v", job.url, err))
			_, _ = fmt.Fprintf(stderr, "error: %s: %v\n", job.url, err)
		}
	}

	if len(failures) == 0 {
		if !cli.Quiet {
			_, _ = fmt.Fprintf(stdout, "completed %d/%d downloads\n", len(jobs), len(jobs))
		}
		return nil
	}

	_, _ = fmt.Fprintf(stderr, "completed %d/%d downloads\nfailed:\n%s\n", len(jobs)-len(failures), len(jobs), strings.Join(failures, "\n"))
	return fmt.Errorf("%d download(s) failed", len(failures))
}

func (cli CLI) batchJobs(path string) ([]downloadJob, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("could not open input file: %w", err)
	}
	defer func() { _ = file.Close() }()

	seen := make(map[string]int)
	var jobs []downloadJob
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		raw := strings.TrimSpace(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "#") {
			continue
		}

		url := strings.Fields(raw)[0]
		output := strings.TrimSpace(strings.TrimPrefix(raw, url))

		job, err := cli.newJob(url, output, seen)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, line, err)
		}

		jobs = append(jobs, job)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("could not read input file: %w", err)
	}
	if len(jobs) == 0 {
		return nil, errors.New("input file did not contain any URLs")
	}

	return jobs, nil
}

// newJob derives the output path when output is empty; seen numbers repeated derived names.
func (cli CLI) newJob(rawURL, output string, seen map[string]int) (downloadJob, error) {
	parsed, err := parseHTTPURL(rawURL)
	if err != nil {
		return downloadJob{}, err
	}

	if output == "" {
		output = deriveOutputPath(parsed.Path, cli.OutputDir, seen)
	}

	if err := validateOutput(output, cli.Overwrite); err != nil {
		return downloadJob{}, err
	}

	return downloadJob{url: rawURL, output: output}, nil
}

func parseHTTPURL(raw string) (*url.URL, error) {
	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	switch parsed.Scheme {
	case "http", "https":
		// ParseRequestURI keeps a #fragment inside Path; Parse splits it off.
		return url.Parse(raw)
	default:
		return nil, fmt.Errorf("URL must use http or https, got %q", parsed.Scheme)
	}
}

func validateOutput(output string, overwrite bool) error {
	if strings.ToLower(filepath.Ext(output)) != ".mp4" {
		return errors.New("output path must end in .mp4")
	}

	if _, err := os.Stat(output); err == nil && !overwrite {
		return fmt.Errorf("%s already exists; pass --overwrite to replace it", output)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("could not inspect output path: %w", err)
	}

	return nil
}

func validateOutputDir(outputDir string) error {
	info, err := os.Stat(outputDir)
	if err != nil {
		return fmt.Errorf("could not inspect output directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("output directory is not a directory: %s", outputDir)
	}
	return nil
}

func deriveOutputPath(urlPath, outputDir string, seen map[string]int) string {
	name := sanitizeFilename(derivedNameFromPath(urlPath))
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = "download"
	}

	filename := base + ".mp4"
	seen[filename]++
	if seen[filename] > 1 {
		filename = fmt.Sprintf("%s-%d.mp4", base, seen[filename])
	}

	return filepath.Join(outputDir, filename)
}

func derivedNameFromPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	for i := len(parts) - 1; i >= 0; i-- {
		part := strings.TrimSpace(parts[i])
		if part == "" || isGenericPlaylistName(part) {
			continue
		}
		return part
	}
	return ""
}

func isGenericPlaylistName(name string) bool {
	switch strings.TrimSuffix(strings.ToLower(name), ".m3u8") {
	case "seg", "index", "master", "playlist", "manifest":
		return true
	default:
		return false
	}
}

func sanitizeFilename(name string) string {
	var builder strings.Builder
	for _, char := range name {
		switch {
		case char >= 'a' && char <= 'z':
			builder.WriteRune(char)
		case char >= 'A' && char <= 'Z':
			builder.WriteRune(char)
		case char >= '0' && char <= '9':
			builder.WriteRune(char)
		case char == '.', char == '-', char == '_', char == ' ':
			builder.WriteRune(char)
		default:
			builder.WriteRune('-')
		}
	}

	return strings.Trim(builder.String(), ".- _")
}
