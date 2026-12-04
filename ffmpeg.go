package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

type progressUpdate struct {
	processed time.Duration
	speed     string
}

func (cli CLI) runFFmpeg(ctx context.Context, ffmpeg string, job downloadJob, probe probeResult, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, ffmpeg, ffmpegArgs(job.url, job.output, cli.Overwrite, cli.Verbose, probe.mappings)...)

	if cli.Verbose {
		cmd.Stdout = stdout
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg failed: %w", err)
		}
		return nil
	}

	progress, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("could not read ffmpeg progress: %w", err)
	}

	var ffmpegErr bytes.Buffer
	cmd.Stderr = &ffmpegErr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start ffmpeg: %w", err)
	}

	update, stop := func(progressUpdate) {}, func() error { return nil }
	if !cli.Quiet {
		update, stop = showProgress(stdout, probe.duration)
	}

	scanErr := scanProgress(progress, update)
	runErr := cmd.Wait()
	if err := stop(); err != nil && runErr == nil {
		runErr = err
	}
	if scanErr != nil && runErr == nil {
		runErr = scanErr
	}

	if runErr != nil {
		message := strings.TrimSpace(ffmpegErr.String())
		if message != "" {
			return fmt.Errorf("ffmpeg failed: %w\n%s", runErr, message)
		}
		return fmt.Errorf("ffmpeg failed: %w", runErr)
	}

	return nil
}

func ffmpegArgs(inputURL, output string, overwrite, verbose bool, mappings []int) []string {
	args := []string{"-hide_banner"}

	if overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}

	if !verbose {
		args = append(args, "-loglevel", "error", "-progress", "pipe:1", "-stats_period", "1")
	}

	args = append(args, "-i", inputURL)

	for _, mapping := range mappings {
		args = append(args, "-map", fmt.Sprintf("0:%d", mapping))
	}

	args = append(args,
		"-c", "copy",
		"-bsf:a", "aac_adtstoasc",
		output,
	)

	return args
}

func scanProgress(reader io.Reader, update func(progressUpdate)) error {
	scanner := bufio.NewScanner(reader)

	var current progressUpdate
	for scanner.Scan() {
		key, value, ok := strings.Cut(scanner.Text(), "=")
		if !ok {
			continue
		}

		switch key {
		case "out_time_ms":
			// ffmpeg reports out_time_ms in microseconds.
			if processed, err := time.ParseDuration(value + "us"); err == nil {
				current.processed = processed
			}
		case "speed":
			current.speed = value
		case "progress":
			update(current)
		}
	}

	return scanner.Err()
}
