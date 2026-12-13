package main

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndSaveImageFormats(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 255})

	formats := []struct {
		ext, mime string
		encode    func(*os.File) error
	}{
		{".png", "image/png", func(f *os.File) error { return png.Encode(f, src) }},
		{".jpg", "image/jpeg", func(f *os.File) error { return jpeg.Encode(f, src, nil) }},
		{".gif", "image/png", func(f *os.File) error { return gif.Encode(f, src, nil) }},
	}
	for _, tc := range formats {
		path := filepath.Join(dir, "input"+tc.ext)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := tc.encode(f); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		loaded, err := loadImage(path)
		if err != nil {
			t.Fatal(err)
		}
		if loaded.MIMEType != tc.mime {
			t.Errorf("%s MIME = %q, want %q", tc.ext, loaded.MIMEType, tc.mime)
		}
	}

	pngData := encodePNG(t, src)
	pngPath := filepath.Join(dir, "unchanged.png")
	if err := saveImage(pngPath, pngData); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, pngData.Data) {
		t.Error("matching PNG should be written without re-encoding")
	}
	if err := saveImage(filepath.Join(dir, "converted.jpg"), pngData); err != nil {
		t.Fatal(err)
	}
	if _, format, err := image.DecodeConfig(mustRead(t, filepath.Join(dir, "converted.jpg"))); err != nil || format != "jpeg" {
		t.Errorf("converted JPEG format = %q, err = %v", format, err)
	}
	if err := saveImage(filepath.Join(dir, "bad.webp"), pngData); err == nil {
		t.Error("unsupported output extension was accepted")
	}
}

func encodePNG(t testing.TB, img image.Image) imageData {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return imageData{Data: buf.Bytes(), MIMEType: "image/png"}
}

func mustRead(t testing.TB, path string) *bytes.Reader {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(data)
}
