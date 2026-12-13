package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeImageTasks(t *testing.T) {
	dir := t.TempDir()
	rgba := fixtureImage(t, color.NRGBA{R: 255, A: 125})
	mask := fixtureImage(t, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	basePath, maskPath := filepath.Join(dir, "base.png"), filepath.Join(dir, "input-mask.png")
	for path, img := range map[string]imageData{basePath: rgba, maskPath: mask} {
		if err := os.WriteFile(path, img.Data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	svg := []byte("<svg><g/></svg>")
	for _, tc := range []struct {
		name   string
		args   []string
		config geminiImageConfig
		count  int
	}{
		{"native", []string{"edit colors", "--transparent", "--session", filepath.Join(dir, "session.json"), "-i", basePath, "--resolution", "8K", "-a", "4:3"}, geminiImageConfig{Background: "TRANSPARENT", ImageSize: "8K", AspectRatio: "4:3"}, 1},
		{"upscale", []string{"--upscale", "-i", basePath + "," + maskPath}, geminiImageConfig{Task: "UPSCALE", ImageSize: "2K"}, 2},
		{"mask", []string{"replace", "--mask", maskPath, "-i", basePath, "--opaque"}, geminiImageConfig{Background: "OPAQUE"}, 1},
		{"layers", []string{"sky, house, tree", "--layers", "3", "-i", basePath}, geminiImageConfig{}, 3},
		{"svg", []string{"concert poster"}, geminiImageConfig{Task: "SVG_LAYERING"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stem := filepath.Join(dir, tc.name)
			output := stem + ".png"
			if tc.name == "svg" {
				output = stem + ".svg"
			}
			o, err := parseArgs(append(tc.args, "-o", output))
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != "/v1beta/models/gemini-nano-banana-3:generateContent" {
					t.Errorf("wrong endpoint %v", r.URL)
				}
				var req geminiRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				cfg := req.GenerationConfig.ImageConfig
				if cfg == nil {
					cfg = &geminiImageConfig{}
				}
				if *cfg != tc.config {
					t.Errorf("config = %+v", cfg)
				}
				parts := req.Contents[0].Parts
				switch tc.name {
				case "upscale":
					if len(parts) != 2 || parts[0].InlineData == nil || parts[1].InlineData == nil {
						t.Errorf("not image-only: %+v", parts)
					}
				case "native":
					if parts[0].Text != "edit colors" {
						t.Errorf("prompt changed: %v", parts)
					}
				case "mask":
					if len(parts) != 3 || parts[1].ImageMetadata == nil || parts[1].ImageMetadata.ReferenceType != "BASE_IMAGE" || parts[2].ImageMetadata == nil || parts[2].ImageMetadata.ReferenceType != "MASK" {
						t.Errorf("mask roles: %+v", parts)
					}
				case "layers":
					if !strings.Contains(parts[0].Text, "3 separate") || !strings.Contains(parts[0].Text, "sky, house, tree") {
						t.Errorf("layers: %+v", parts)
					}
				}
				var response []geminiPart
				if tc.name == "svg" {
					response = append(response, geminiPart{InlineData: &geminiInlineData{MIMEType: "image/svg+xml", Data: base64.StdEncoding.EncodeToString(svg)}})
				}
				for i := 0; i < tc.count; i++ {
					response = append(response, geminiPart{InlineData: &geminiInlineData{MIMEType: "image/png", Data: base64.StdEncoding.EncodeToString(rgba.Data)}})
				}
				json.NewEncoder(w).Encode(map[string]any{"candidates": []any{map[string]any{"content": geminiContent{Role: "model", Parts: response}}}})
			}))
			defer server.Close()
			client := &geminiClient{apiKey: "test", baseURL: server.URL + "/v1beta", httpClient: server.Client()}
			if err := run(context.Background(), o, client, io.Discard); err != nil {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatalf("calls = %d", calls)
			}
			for i := 1; i <= tc.count; i++ {
				got, err := os.ReadFile(numberedImagePath(stem+".png", i))
				if err != nil || !bytes.Equal(got, rgba.Data) {
					t.Fatalf("missing or modified PNG %d: %v", i, err)
				}
			}
			if tc.name == "svg" {
				if got, err := os.ReadFile(output); err != nil || !bytes.Equal(got, svg) {
					t.Fatal("missing SVG", err)
				}
			}
		})
	}
}

func TestImageTaskErrors(t *testing.T) {
	for _, args := range [][]string{
		{"cat", "-m", "flash"}, {"cat", "-m", "gemini-nano-banana-2.1"}, {"cat", "--save-intermediates"},
		{"--upscale"}, {"--upscale", "-i", "in.png", "--image-size", "1K"}, {"--upscale", "-i", "in.png", "cat"},
		{"--upscale", "-i", "in.png", "-a", "1:1"}, {"--upscale", "-i", "in.png", "--search", "both"},
		{"cat", "-o", "cat.svg", "-i", "cat.png"},
		{"--upscale", "-i", "movie.mp4"},
		{"cat", "-o", "cat.svg", "--response-json", "cat.png"}, {"cat", "-o", "cat.svg", "--session", "a.json"},
		{"cat", "--layers", "2", "-i", "in.png"}, {"cat", "--layers", "3", "-i", "in.png", "--transparent"},
		{"cat", "-i", "base.png", "--mask", "mask.png", "-o", "mask.png"},
		{"cat", "--mask", "mask.jpg", "-i", "base.png"}, {"cat", "--mask", "mask.png"},
	} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	opaque := fixtureImage(t, color.NRGBA{A: 255})
	if err := (options{transparent: true}).checkImageResult(imageGenerationResult{Images: []imageData{opaque}}, 0); err == nil {
		t.Error("accepted RGB for transparent PNG")
	}
}

// Force the PNG encoder to keep the alpha channel even when all pixels
// are opaque, as can happen with a Gemini response.
type forceAlphaPNG struct{ *image.NRGBA }

func (forceAlphaPNG) Opaque() bool { return false }

func TestTransparentImageAndLayerValidation(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for i := 3; i < len(pixels.Pix); i += 4 {
		pixels.Pix[i] = 255
	}
	opaque := encodePNG(t, forceAlphaPNG{pixels})
	pixels.SetNRGBA(1, 1, color.NRGBA{A: 254})
	translucent := encodePNG(t, pixels)
	small := encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	for _, tc := range []struct {
		name   string
		opts   options
		images []imageData
		want   string
	}{
		{"fully opaque RGBA", options{transparent: true}, []imageData{opaque}, "fully opaque"},
		{"one translucent pixel", options{transparent: true}, []imageData{translucent}, ""},
		{"opaque background", options{layers: 3}, []imageData{opaque, translucent, translucent}, ""},
		{"opaque foreground", options{layers: 3}, []imageData{opaque, translucent, opaque}, "layer 3: expected transparency"},
		{"different canvas", options{layers: 3}, []imageData{opaque, small, translucent}, "layer 2: dimensions 1x1 differ from background 2x2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.opts.checkImageResult(imageGenerationResult{Images: tc.images}, 0)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got %v, wanted %q", err, tc.want)
			}
		})
	}
}

func TestInvalidLayersPreserveRawResponseOnly(t *testing.T) {
	dir := t.TempDir()
	o := options{prompt: "split", model: defaultModel, layers: 3, input: "base.png", output: filepath.Join(dir, "out.png"), session: filepath.Join(dir, "session.json"), responseJSON: filepath.Join(dir, "raw.json")}
	before := map[string]string{
		o.session: `{"model":"` + defaultModel + `","contents":[]}`,
		o.output:  "existing image",
	}
	for path, data := range before {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result := imageGenerationResult{
		RawResponse: []byte("{ \"candidates\": [] }\n"),
		Images:      []imageData{fixtureImage(t, color.NRGBA{A: 255})},
	}
	client := &fakeAdvancedImageGenerator{results: []imageGenerationResult{result}}
	err := runAdvancedImage(context.Background(), o, client, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "expected 3 layers") {
		t.Fatalf("wrong error: %v", err)
	}
	for path, want := range before {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("changed %s: %q, %v", path, got, err)
		}
	}
	if got, err := os.ReadFile(o.responseJSON); err != nil || !bytes.Equal(got, result.RawResponse) {
		t.Fatalf("raw response: %q, %v", got, err)
	}
	if info, err := os.Stat(o.responseJSON); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("expected private raw response: %v, %v", info, err)
	}
}
