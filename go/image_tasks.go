package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/color"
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
	if o.transparent || o.layers != 0 {
		if len(r.Images) == 0 {
			return errors.New("expected transparent PNG output")
		}
		for i, img := range r.Images {
			if i == 0 && o.layers != 0 {
				continue
			}
			cfg, err := png.DecodeConfig(bytes.NewReader(img.Data))
			if err != nil || img.MIMEType != "image/png" || (cfg.ColorModel != color.NRGBAModel && cfg.ColorModel != color.NRGBA64Model) {
				return errors.New("expected RGBA PNG from Gemini for transparent output")
			}
		}
	}
	return nil
}
