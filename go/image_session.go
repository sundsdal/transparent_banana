package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type imageAdvancedGenerator interface {
	generateImageAdvanced(context.Context, imageGenerationRequest) (imageGenerationResult, error)
	prepareImageInputs(context.Context, []string) ([]geminiPart, error)
}

type imageSession struct {
	Model    string            `json:"model"`
	Contents []json.RawMessage `json:"contents"`
}

func loadImageSession(path, model string) (imageSession, error) {
	session := imageSession{Model: model}
	if path == "" {
		return session, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return session, nil
	}
	if err != nil {
		return session, fmt.Errorf("read image session: %w", err)
	}
	var kind struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &kind); err == nil && kind.Kind == "video" {
		return session, errors.New("session file is a video session, not an image session")
	}
	if err := json.Unmarshal(data, &session); err != nil {
		return session, fmt.Errorf("decode image session: %w", err)
	}
	if session.Model != model {
		return session, fmt.Errorf("image session model %q does not match selected model %q", session.Model, model)
	}
	return session, nil
}

func saveImageSession(path string, session imageSession) error {
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("encode image session: %w", err)
	}
	return atomicWriteFile(path, append(data, '\n'), 0o600)
}

func runAdvancedImage(ctx context.Context, o options, client imageAdvancedGenerator, out io.Writer) error {
	start := time.Now()
	session, err := loadImageSession(o.session, o.model)
	if err != nil {
		return err
	}
	var paths []string
	if o.input != "" {
		for _, raw := range strings.Split(o.input, ",") {
			path := strings.TrimSpace(raw)
			if path == "" {
				return errors.New("input paths cannot be empty")
			}
			paths = append(paths, path)
		}
	}
	if o.mask != "" {
		paths = append(paths, o.mask)
	}
	imageCount := 0
	for _, path := range paths {
		mime, _, err := mediaMIME(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(mime, "image/") {
			imageCount++
		} else if o.upscale || o.layers != 0 || o.mask != "" {
			return errors.New("this task requires image inputs only")
		}
	}
	if imageCount > 14 {
		return errors.New("Nano Banana 3 supports at most 14 input images")
	}
	if o.mask != "" {
		if err := validateMask(paths[0], o.mask); err != nil {
			return err
		}
	}
	parts, err := client.prepareImageInputs(ctx, paths)
	if err != nil {
		return err
	}
	requestOpts := imageRequestOptions{
		Aspect: o.aspect, Size: o.imageSize, Thinking: o.thinking,
		Search: o.search, IncludeThoughts: o.includeThoughts, Text: o.text,
	}
	if o.mask != "" {
		if len(parts) != 2 {
			return errors.New("expected a base image and mask")
		}
		parts[0].ImageMetadata = &imageMetadata{ReferenceType: "BASE_IMAGE"}
		parts[1].ImageMetadata = &imageMetadata{ReferenceType: "MASK"}
	}
	if o.transparent {
		requestOpts.Background = "TRANSPARENT"
	} else if o.opaque || strings.ToLower(filepath.Ext(o.output)) != ".png" {
		requestOpts.Background = "OPAQUE"
	}
	if o.upscale {
		requestOpts.Task = "UPSCALE"
	}
	if o.svg {
		requestOpts.Task = "SVG_LAYERING"
	}
	if o.layers != 0 {
		o.prompt = fmt.Sprintf("Decompose this image into %d separate full-canvas PNG layers in stacking order. First return the fully inpainted background, then each foreground layer on transparent pixels at its original position and scale. %s", o.layers, o.prompt)
	}
	content, err := imageContent(o.prompt, parts)
	if err != nil {
		return err
	}
	contents := append(append([]json.RawMessage(nil), session.Contents...), content)
	if o.upscale {
		fmt.Fprintln(out, "Upscaling images...")
	} else if len(paths) > 0 {
		fmt.Fprintln(out, "Editing image...")
	} else {
		fmt.Fprintln(out, "Generating image...")
	}
	apiStart := time.Now()
	result, err := client.generateImageAdvanced(ctx, imageGenerationRequest{Model: o.model, Contents: contents, Options: requestOpts})
	apiTime := time.Since(apiStart)
	// Preserve a paid response even if decoding or task validation fails.
	if o.responseJSON != "" && len(result.RawResponse) > 0 && ctx.Err() == nil {
		if saveErr := atomicWriteFile(o.responseJSON, result.RawResponse, 0o600); saveErr != nil {
			return errors.Join(err, saveErr)
		}
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := o.checkImageResult(result, len(paths)); err != nil {
		return err
	}
	if err := saveImageResult(o.output, result, o.includeThoughts); err != nil {
		return err
	}
	if o.session != "" {
		if len(result.ModelContent) == 0 {
			return errors.New("Gemini did not return model content for session")
		}
		session.Contents = append(contents, result.ModelContent)
		if err := saveImageSession(o.session, session); err != nil {
			return err
		}
	}
	if len(result.SVG) > 0 {
		fmt.Fprintf(out, "SVG saved to: %s.svg\n", strings.TrimSuffix(o.output, filepath.Ext(o.output)))
	}
	for i := range result.Images {
		fmt.Fprintf(out, "Image saved to: %s\n", numberedImagePath(o.output, i+1))
	}
	if o.text {
		for _, segment := range result.Segments {
			if segment.Kind == "text" && !segment.Thought {
				fmt.Fprintln(out, segment.Text)
			}
		}
	}
	if len(result.Images) > 1 || result.hasVisibleText() {
		fmt.Fprintf(out, "Result manifest: %s\n", strings.TrimSuffix(o.output, filepath.Ext(o.output))+".md")
	}
	printGroundingSources(out, result)
	if o.timings {
		total := time.Since(start)
		fmt.Fprintf(out, "Timing: API %s, local %s, total %s\n", apiTime.Round(time.Millisecond), (total - apiTime).Round(time.Millisecond), total.Round(time.Millisecond))
	}
	return nil
}

func printGroundingSources(out io.Writer, result imageGenerationResult) {
	for _, source := range groundingSources(result.Grounding) {
		fmt.Fprintf(out, "Source: %s\n", source.URL)
	}
}
