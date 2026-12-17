package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func (c *geminiClient) prepareMusicAudio(ctx context.Context, path string) (omniInput, error) {
	if err := ctx.Err(); err != nil {
		return omniInput{}, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	mimeType := ""
	switch ext {
	case ".wav":
		mimeType = "audio/wav"
	case ".mp3":
		mimeType = "audio/mpeg"
	default:
		return omniInput{}, fmt.Errorf("audio reference %q must have a .wav or .mp3 extension", path)
	}

	info, err := os.Stat(path)
	if err != nil {
		return omniInput{}, fmt.Errorf("inspect audio reference %q: %w", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return omniInput{}, fmt.Errorf("audio reference %q must be a nonempty regular file", path)
	}
	source, err := os.Open(path)
	if err != nil {
		return omniInput{}, fmt.Errorf("open audio reference %q: %w", path, err)
	}
	defer source.Close()

	// A WAV signature needs the first 12 bytes. Large inputs are streamed by uploadFile.
	readLimit := int64(12)
	inline := info.Size() <= maxInlineMediaBytes
	if inline {
		readLimit = maxInlineMediaBytes + 1
	}
	data, err := io.ReadAll(io.LimitReader(source, readLimit))
	if err != nil {
		return omniInput{}, fmt.Errorf("read audio reference %q: %w", path, err)
	}
	if actualExt, err := musicAudioExt("", data); err != nil || actualExt != ext {
		return omniInput{}, fmt.Errorf("audio reference %q does not have a valid %s header", path, ext)
	}

	input := omniInput{Type: "audio", MIMEType: mimeType}
	if inline && len(data) <= maxInlineMediaBytes {
		input.Data = base64.StdEncoding.EncodeToString(data)
		return input, nil
	}
	file, err := c.uploadFile(ctx, path, mimeType)
	if err != nil {
		return omniInput{}, err
	}
	file, err = c.waitForFile(ctx, file)
	if err != nil {
		return omniInput{}, err
	}
	if file.URI == "" {
		return omniInput{}, fmt.Errorf("Gemini upload of audio reference %q returned no file URI", path)
	}
	input.URI = file.URI
	return input, nil
}
