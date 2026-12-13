package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func (o *options) validateImageTask() error {
	if o.transparent && o.opaque {
		return errors.New("choose either --transparent or --opaque")
	}
	if filepath.Ext(o.output) == ".svg" {
		o.svg = true
		o.output = strings.TrimSuffix(o.output, ".svg") + ".png"
	}
	if o.svg || o.upscale || o.layers != 0 || o.mask != "" {
		for _, raw := range strings.Split(o.input, ",") {
			path := strings.TrimSpace(raw)
			if path == "" {
				continue
			}
			mime, _, err := mediaMIME(path)
			if err != nil {
				return err
			}
			if !strings.HasPrefix(mime, "image/") {
				return errors.New("this task requires image inputs only")
			}
			if collision, err := imageArtifactCollision(*o, path); err != nil {
				return err
			} else if collision {
				return errors.New("input image must differ from output artifacts")
			}
		}
	}
	if o.svg || o.upscale {
		if o.session != "" || (o.search != "" && o.search != "none") {
			return errors.New("upscaling and SVG generation require a single turn without search")
		}
	}
	if o.upscale {
		if o.prompt != "" || o.input == "" || o.aspect != "" || o.text || o.thinking != "" || o.includeThoughts || o.svg || o.layers != 0 || o.mask != "" {
			return errors.New("--upscale requires image inputs only, without a prompt, aspect ratio, text, thinking or other image tasks")
		}
		if o.imageSize == "" {
			o.imageSize = "2K"
		}
		if o.imageSize == "1K" {
			return errors.New("--upscale requires 2K, 4K or 8K")
		}
	}
	if o.layers != 0 || o.mask != "" {
		if o.input == "" || strings.Contains(o.input, ",") || o.svg || (o.layers != 0 && o.mask != "") {
			return errors.New("use --layers or --mask with one input image and raster output")
		}
	}
	if o.layers != 0 {
		if o.layers < 3 || o.layers > 6 || o.transparent || o.opaque || !strings.EqualFold(filepath.Ext(o.output), ".png") {
			return errors.New("--layers requires 3 to 6 layers, PNG output and automatic background")
		}
		if o.thinking == "" {
			o.thinking = "high"
		}
	}
	if o.mask != "" {
		if !strings.EqualFold(filepath.Ext(o.mask), ".png") {
			return errors.New("--mask requires a PNG")
		}
		if collision, err := imageArtifactCollision(*o, o.mask); err != nil {
			return err
		} else if collision {
			return errors.New("mask path must differ from image output artifacts")
		}
	}
	return nil
}

// Check the mask before preparing inputs, which may upload large files.
func validateMask(base, mask string) error {
	f, err := os.Open(mask)
	if err != nil {
		return err
	}
	defer f.Close()
	m, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("decode mask PNG: %w", err)
	}
	// Camera JPEG dimensions may swap after EXIF orientation. Let Gemini
	// check oriented dimensions and formats the standard library cannot read.
	if strings.EqualFold(filepath.Ext(base), ".png") {
		src, err := os.Open(base)
		if err != nil {
			return err
		}
		defer src.Close()
		cfg, err := png.DecodeConfig(src)
		if err != nil {
			return fmt.Errorf("decode base PNG: %w", err)
		}
		if cfg.Width != m.Bounds().Dx() || cfg.Height != m.Bounds().Dy() {
			return errors.New("mask must match the base image dimensions")
		}
	}
	for y := 0; y < m.Bounds().Dy(); y++ {
		for x := 0; x < m.Bounds().Dx(); x++ {
			r, g, b, _ := m.At(x, y).RGBA()
			if r >= 0x8000 && g >= 0x8000 && b >= 0x8000 {
				return nil
			}
		}
	}
	return errors.New("mask must have at least one white pixel")
}

func (o options) checkImageResult(r imageGenerationResult, inputs int) error {
	if o.svg && (len(r.SVG) == 0 || len(r.Images) == 0) {
		return errors.New("expected a layered SVG and a preview image")
	}
	if o.upscale && len(r.Images) != inputs {
		return fmt.Errorf("expected %d upscaled images, received %d", inputs, len(r.Images))
	}
	if o.layers != 0 && len(r.Images) != o.layers {
		return fmt.Errorf("expected %d layers, received %d", o.layers, len(r.Images))
	}
	if o.layers != 0 {
		background, _, err := image.DecodeConfig(bytes.NewReader(r.Images[0].Data))
		if err != nil {
			return fmt.Errorf("decode background layer: %w", err)
		}
		canvas := image.Pt(background.Width, background.Height)
		for i, layer := range r.Images[1:] {
			if err := checkTransparentPNG(layer, canvas); err != nil {
				return fmt.Errorf("layer %d: %w", i+2, err)
			}
		}
	} else if o.transparent {
		if len(r.Images) == 0 {
			return errors.New("expected transparent PNG output")
		}
		for i, img := range r.Images {
			if err := checkTransparentPNG(img, image.Point{}); err != nil {
				return fmt.Errorf("image %d: %w", i+1, err)
			}
		}
	}
	return nil
}

// A zero canvas allows any size for standalone transparent images.
func checkTransparentPNG(img imageData, canvas image.Point) error {
	if img.MIMEType != "image/png" {
		return fmt.Errorf("expected RGBA PNG, got %s", img.MIMEType)
	}
	decoded, err := png.Decode(bytes.NewReader(img.Data))
	if err != nil {
		return fmt.Errorf("decode transparent PNG: %w", err)
	}
	if size := decoded.Bounds().Size(); canvas != (image.Point{}) && size != canvas {
		return fmt.Errorf("dimensions %dx%d differ from background %dx%d", size.X, size.Y, canvas.X, canvas.Y)
	}
	switch pixels := decoded.(type) {
	case *image.NRGBA:
		if !pixels.Opaque() {
			return nil
		}
	case *image.NRGBA64:
		if !pixels.Opaque() {
			return nil
		}
	default:
		return errors.New("expected RGBA PNG from Gemini for transparent output")
	}
	return errors.New("expected transparency, but every pixel is fully opaque")
}
