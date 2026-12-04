package main

import (
	"fmt"
	"io"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

// showProgress draws a progress bar, or a spinner when total is unknown, on out until stop is called.
func showProgress(out io.Writer, total time.Duration) (update func(progressUpdate), stop func() error) {
	program := tea.NewProgram(newProgressModel(total), tea.WithOutput(out), tea.WithInput(nil))
	done := make(chan error, 1)
	go func() {
		_, err := program.Run()
		done <- err
	}()

	update = func(msg progressUpdate) { program.Send(msg) }
	stop = func() error {
		program.Quit()
		return <-done
	}
	return update, stop
}

type progressModel struct {
	spinner   spinner.Model
	progress  progress.Model
	processed time.Duration
	speed     string
	total     time.Duration
}

func newProgressModel(total time.Duration) progressModel {
	s := spinner.New()
	s.Spinner = spinner.Dot

	p := progress.New(progress.WithDefaultGradient(), progress.WithoutPercentage())
	p.Width = 32

	return progressModel{spinner: s, progress: p, total: total}
}

func (m progressModel) Init() tea.Cmd {
	return m.spinner.Tick
}

func (m progressModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressUpdate:
		if msg.processed > 0 {
			m.processed = msg.processed
		}
		if msg.speed != "" {
			m.speed = msg.speed
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	default:
		return m, nil
	}
}

func (m progressModel) View() string {
	processed := formatDuration(m.processed)

	speed := "unknown"
	if m.speed != "" && m.speed != "N/A" {
		speed = m.speed
	}

	if m.total > 0 {
		percent := min(float64(m.processed)/float64(m.total), 1)
		return fmt.Sprintf(
			"Downloading %s %3.0f%%  %s / %s  speed %s\n",
			m.progress.ViewAs(percent),
			percent*100,
			processed,
			formatDuration(m.total),
			speed,
		)
	}

	return fmt.Sprintf("%s Downloading... processed %s, speed %s\n", m.spinner.View(), processed, speed)
}

func formatDuration(duration time.Duration) string {
	total := int64(duration.Round(time.Second).Seconds())
	hours := total / 3600
	minutes := (total % 3600) / 60
	seconds := total % 60

	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}
