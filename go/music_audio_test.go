package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestPrepareMusicAudioInline(t *testing.T) {
	for _, test := range []struct {
		name     string
		contents string
		mimeType string
	}{
		{"reference.WAV", "RIFF\x00\x00\x00\x00WAVE", "audio/wav"},
		{"reference.mp3", "\xff\xfb\x90\x00", "audio/mpeg"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := writeMediaTestFile(t, test.name, []byte(test.contents))
			client := &geminiClient{}
			got, err := client.prepareMusicAudio(context.Background(), path)
			want := omniInput{
				Type:     "audio",
				MIMEType: test.mimeType,
				Data:     base64.StdEncoding.EncodeToString([]byte(test.contents)),
			}
			if err != nil || got != want {
				t.Fatalf("prepareMusicAudio = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

func TestPrepareMusicAudioRejectsInvalidInput(t *testing.T) {
	for _, test := range []struct {
		name     string
		contents string
		wantErr  string
	}{
		{"reference.flac", "fLaC", "extension"},
		{"empty.wav", "", "nonempty regular file"},
		{"invalid.wav", "RIFF", "valid .wav header"},
		{"mislabeled.mp3", "RIFF\x00\x00\x00\x00WAVE", "valid .mp3 header"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := writeMediaTestFile(t, test.name, []byte(test.contents))
			client := &geminiClient{}
			if _, err := client.prepareMusicAudio(context.Background(), path); err == nil || !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("prepareMusicAudio error = %v; want %q", err, test.wantErr)
			}
		})
	}
}

func TestPrepareMusicAudioUploadsLargeFile(t *testing.T) {
	const size = maxInlineMediaBytes + 1
	const uri = "https://generativelanguage.googleapis.com/v1beta/files/audio-reference"
	path := writeMediaTestFile(t, "reference.mp3", []byte("ID3\x04\x00\x00\x00\x00\x00\x00"))
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "POST /upload/v1beta/files":
			if r.Header.Get("X-Goog-Upload-Header-Content-Type") != "audio/mpeg" ||
				r.Header.Get("X-Goog-Upload-Header-Content-Length") != strconv.Itoa(size) {
				t.Errorf("unexpected upload metadata: %v", r.Header)
			}
			w.Header().Set("X-Goog-Upload-URL", "http://"+r.Host+"/upload/v1beta/files/session")
		case "POST /upload/v1beta/files/session":
			if bytesRead, err := io.Copy(io.Discard, r.Body); err != nil || bytesRead != size {
				t.Errorf("read %d upload bytes, %v; want %d", bytesRead, err, size)
			}
			fmt.Fprintf(w, `{"file":{"name":"files/audio-reference","state":"PROCESSING","uri":%q}}`, uri)
		case "GET /v1beta/files/audio-reference":
			fmt.Fprintf(w, `{"name":"files/audio-reference","state":"ACTIVE","uri":%q}`, uri)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &geminiClient{apiKey: "key", baseURL: server.URL + "/v1beta", httpClient: server.Client()}
	got, err := client.prepareMusicAudio(context.Background(), path)
	want := omniInput{Type: "audio", MIMEType: "audio/mpeg", URI: uri}
	if err != nil || got != want {
		t.Fatalf("prepareMusicAudio = %+v, %v; want %+v", got, err, want)
	}
}
