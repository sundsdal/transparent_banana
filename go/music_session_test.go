package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunMusicSession(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session.json")
	var request map[string]any
	interactionID := "music-first"
	status := "completed"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = nil
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		fmt.Fprintf(w, `{"id":%q,"status":%q,"steps":[{"type":"model_output","content":[%s]}]}`, interactionID, status, audioBlock("audio/mpeg", testMP3))
	}))
	defer server.Close()
	client := &geminiClient{apiKey: "test-key", baseURL: server.URL, httpClient: server.Client()}
	var stdout, log bytes.Buffer
	run := func(args ...string) error {
		stdout.Reset()
		log.Reset()
		return runMusicCommand(context.Background(), args, client, strings.NewReader(""), &stdout, &log)
	}
	checkTurn := func(previousID string) {
		t.Helper()
		if request["model"] != "lyria-4" || request["store"] != true {
			t.Fatalf("unexpected model or storage flag: %v", request)
		}
		if previousID == "" {
			if _, present := request["previous_interaction_id"]; present {
				t.Fatalf("first request has a previous interaction: %v", request)
			}
		} else if request["previous_interaction_id"] != previousID {
			t.Fatalf("previous interaction = %v, want %q", request["previous_interaction_id"], previousID)
		}
		if !bytes.Equal(stdout.Bytes(), testMP3) || !strings.Contains(log.String(), interactionID) {
			t.Fatalf("stdout = %q, log = %q", stdout.Bytes(), log.String())
		}
	}
	readSession := func(wantID string) []byte {
		t.Helper()
		data, err := os.ReadFile(sessionFile)
		if err != nil {
			t.Fatal(err)
		}
		var saved map[string]any
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved["kind"] != "music" || saved["version"] != float64(1) || saved["model"] != "lyria-4" || saved["last_interaction_id"] != wantID {
			t.Fatalf("saved session = %v", saved)
		}
		info, err := os.Stat(sessionFile)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("session permissions = %o", info.Mode().Perm())
		}
		return data
	}

	if err := run("piano", "--session", sessionFile, "-o", "-"); err != nil {
		t.Fatal(err)
	}
	checkTurn("")
	readSession("music-first")

	interactionID = "music-second"
	if err := run("add percussion", "--session", sessionFile, "--previous-interaction-id", "music-first", "-o", "-"); err != nil {
		t.Fatal(err)
	}
	checkTurn("music-first")
	saved := readSession("music-second")
	assertUnchanged := func() {
		t.Helper()
		if data := readSession("music-second"); !bytes.Equal(data, saved) {
			t.Fatalf("session bytes changed: %s", data)
		}
	}

	for _, args := range [][]string{
		{"add bass", "--session", sessionFile, "--previous-interaction-id", "conflict", "-o", "-"},
		{"add bass", "--session", sessionFile, "--response-json", sessionFile, "-o", "-"},
		{"add bass", "--session", sessionFile, "-m", "lyria-3.5", "-o", "-"},
		{"add bass", "--store", "-m", "clip", "-o", "-"},
		{"add bass", "--previous-interaction-id", "music-second", "-m", "lyria-3.5", "-o", "-"},
	} {
		request = nil
		if err := run(args...); err == nil || request != nil {
			t.Fatalf("invalid arguments %q: err = %v, request = %v", args, err, request)
		}
		assertUnchanged()
	}

	status = "failed"
	interactionID = "music-failed"
	if err := run("add bass", "--session", sessionFile, "-o", "-"); err == nil {
		t.Fatal("API failure should fail the command")
	}
	assertUnchanged()

	status = "completed"
	interactionID = "music-unsaved"
	if err := run("add bass", "--session", sessionFile, "-o", filepath.Join(sessionFile, "take.mp3")); err == nil {
		t.Fatal("output failure should fail the command")
	}
	assertUnchanged()

	interactionID = ""
	if err := run("add bass", "--session", sessionFile, "-o", "-"); err == nil {
		t.Fatal("missing interaction ID should fail the session turn")
	}
	if request["previous_interaction_id"] != "music-second" {
		t.Fatalf("implicit continuation request = %v", request)
	}
	assertUnchanged()

	interactionID = "music-stored"
	if err := run("piano", "--store", "-o", "-"); err != nil {
		t.Fatal(err)
	}
	checkTurn("")

	interactionID = "music-branch"
	if err := run("add piano", "--previous-interaction-id", "music-stored", "-o", "-"); err != nil {
		t.Fatal(err)
	}
	checkTurn("music-stored")

	for _, data := range []string{
		`{"kind":"video","version":1,"model":"lyria-4","last_interaction_id":"id"}`,
		`{"kind":"music","version":1,"model":"lyria-3.5","last_interaction_id":"id"}`,
		`{"kind":"music","version":1,"model":"lyria-4","last_interaction_id":123}`,
	} {
		badSession := filepath.Join(dir, "invalid.json")
		if err := os.WriteFile(badSession, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		request = nil
		if err := run("add bass", "--session", badSession, "-o", "-"); err == nil || request != nil {
			t.Fatalf("invalid session %s: err = %v, request = %v", data, err, request)
		}
	}
}

func TestRunMusicSessionOutputWriterFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new.json")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"id":"music-first","status":"completed","steps":[{"type":"model_output","content":[%s]}]}`, audioBlock("audio/mpeg", testMP3))
	}))
	defer server.Close()
	client := &geminiClient{apiKey: "test-key", baseURL: server.URL, httpClient: server.Client()}
	out, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	err = runMusicCommand(context.Background(), []string{"piano", "--session", path, "-o", "-"}, client, strings.NewReader(""), out, io.Discard)
	if err == nil {
		t.Fatal("writing to a closed output should fail")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("session should not be created after output failure: %v", err)
	}
}
