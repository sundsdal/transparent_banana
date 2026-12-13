package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func loadImage(path string) (imageData, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return imageData{}, fmt.Errorf("read image %q: %w", path, err)
	}

	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return imageData{}, fmt.Errorf("decode image %q: %w", path, err)
	}
	mimeType, ok := mimeForFormat(format)
	if !ok {
		return imageData{}, fmt.Errorf("unsupported image format %q in %q (use PNG, JPEG, or GIF)", format, path)
	}
	// Gemini accepts PNG and JPEG uploads, but not GIF. Convert the first GIF
	// frame once while loading; PNG and JPEG retain their original upload bytes.
	if format == "gif" {
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return imageData{}, fmt.Errorf("decode GIF %q: %w", path, err)
		}
		var pngData bytes.Buffer
		encoder := png.Encoder{CompressionLevel: png.BestSpeed}
		if err := encoder.Encode(&pngData, decoded); err != nil {
			return imageData{}, fmt.Errorf("encode GIF %q as PNG: %w", path, err)
		}
		return imageData{Data: pngData.Bytes(), MIMEType: "image/png"}, nil
	}
	return imageData{Data: data, MIMEType: mimeType}, nil
}

func saveImage(path string, data imageData) error {
	ext := strings.ToLower(filepath.Ext(path))
	var format, wantedMIME string
	switch ext {
	case ".png":
		format, wantedMIME = "png", "image/png"
	case ".jpg", ".jpeg":
		format, wantedMIME = "jpeg", "image/jpeg"
	default:
		return fmt.Errorf("unsupported output extension %q (use .png, .jpg, or .jpeg)", ext)
	}

	if data.MIMEType == wantedMIME {
		if err := os.WriteFile(path, data.Data, 0o644); err != nil {
			return fmt.Errorf("write image %q: %w", path, err)
		}
		return nil
	}

	src, _, err := image.Decode(bytes.NewReader(data.Data))
	if err != nil {
		return fmt.Errorf("decode image for %q: %w", path, err)
	}

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create image %q: %w", path, err)
	}
	if format == "png" {
		err = png.Encode(f, src)
	} else {
		err = jpeg.Encode(f, src, &jpeg.Options{Quality: 95})
	}
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("encode image %q: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close image %q: %w", path, err)
	}
	return nil
}

func mimeForFormat(format string) (string, bool) {
	switch format {
	case "png":
		return "image/png", true
	case "jpeg":
		return "image/jpeg", true
	case "gif":
		return "image/gif", true
	default:
		return "", false
	}
}
