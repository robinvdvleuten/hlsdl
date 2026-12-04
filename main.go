package main

import (
	"context"
	"fmt"
	"os"

	"github.com/alecthomas/kong"
)

func main() {
	var cli CLI
	ctx := kong.Parse(&cli,
		kong.Name("hlsdl"),
		kong.Description("Download an HLS stream from an m3u8 manifest to a local mp4 file using ffmpeg."),
		kong.UsageOnError(),
	)

	if err := cli.Run(context.Background(), os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "error: %v\n", err)
		ctx.Exit(1)
	}
}
