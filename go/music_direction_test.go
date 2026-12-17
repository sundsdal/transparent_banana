package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMusicDirections(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"pop", "--duration", "1:30"}, []string{"90 seconds", "pop"}},
		{[]string{"new song", "-i", "riff.mp3", "--task", "style", "--duration", "45s"}, []string{"45 seconds", "new song", "reference"}},
		{[]string{"brass", "-i", "riff.wav", "--task", "arrange"}, []string{"original timeline", "brass"}},
		{[]string{"translate into Norwegian", "--section", "Chorus 2"}, []string{"Chorus 2", "translate into Norwegian"}},
		{[]string{"piano solo", "--task", "edit", "--range", "45-1:10"}, []string{"0:45 to 1:10", "piano solo"}},
		{[]string{"--task", "extend", "--duration", "15"}, []string{"Extend", "15 seconds"}},
		{[]string{"--task", "prepend", "--duration", "10"}, []string{"Prepend", "10-second"}},
		{[]string{"drum break", "--task", "insert", "--at", "60", "--duration", "8"}, []string{"8-second", "1:00", "drum break"}},
		{[]string{"bossa nova", "--task", "cover"}, []string{"Restyle", "bossa nova"}},
		{[]string{"--task", "isolate", "--stem", "vocals"}, []string{"Isolate", "vocals"}},
		{[]string{"--task", "remove", "--stem", "bass", "--section", "Intro"}, []string{"Remove", "bass", "Intro"}},
		{[]string{"--task", "add", "--stem", "saxophone"}, []string{"Add", "saxophone"}},
		{[]string{"--task", "swap", "--stem", "drums", "brushes"}, []string{"Replace", "drums", "brushes"}},
	} {
		args := tc.args
		if !containsValue(args, "-i") && !containsValue(args, "pop") {
			args = append(args, "--previous-interaction-id", "song-1")
		}
		o, err := parseMusicArgs(args)
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		if _, err := o.resolveMusicSession(); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		prompt := o.direct(o.prompt)
		for _, want := range tc.want {
			if !strings.Contains(prompt, want) {
				t.Errorf("%q: %q missing %q", args, prompt, want)
			}
		}
	}
}

func TestMusicInvalidDirections(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--task", "bogus"}, {"--task", "arrange"}, {"--task", "style"},
		{"--task", "isolate"}, {"--stem", "vocals"}, {"--task", "remove", "--stem", "bass,drums"},
		{"--task", "swap", "--stem", "bass", "--stem", "drums"},
		{"--duration", "44"}, {"--duration", "301"}, {"--duration", "4:60"},
		{"--duration", "1:2"}, {"--duration", "45s", "-m", "clip"},
		{"--range", "0:20-0:19"}, {"--range", "0:20-0:20"}, {"--range", "0:20-5:08"},
		{"--section", "Intro", "--range", "0-5"}, {"--section", "Intro", "--task", "extend"},
		{"--at", "5"}, {"--task", "insert"}, {"--task", "insert", "--at", "bad"},
		{"--session", "output-2.mp3"}, {"--session", "output.wav"}, {"--session", "output-lyrics.txt"},
		{"--session", "riff.mp3", "-i", "riff.mp3"}, {"--previous-interaction-id", "bad/id"},
		{"--store=false", "--session", "song.json"}, {"--store=false", "--previous-interaction-id", "id"},
		{"--task", "edit", "--session", filepath.Join(dir, "missing.json")},
		{"--previous-interaction-id", "old", "-i", "riff.mp3"},
		{"--range", "0:01-0:05"}, {"--task", "extend"},
	} {
		o, err := parseMusicArgs(append([]string{"song"}, args...))
		if err == nil {
			_, err = o.resolveMusicSession()
		}
		if err == nil {
			t.Errorf("accepted %q", args)
		}
	}
}

func TestMusicDryRun(t *testing.T) {
	s := filepath.Join(t.TempDir(), "session.json")
	var out bytes.Buffer
	args := []string{"--dry-run", "--session", s, "-i", "unread.wav", "--task", "arrange", "--lyrics", "-", "Folk"}
	err := runMusicCommand(context.Background(), args, &geminiClient{}, strings.NewReader("[Verse]\nSummer"), &out, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"lyria-4", "Store: true", "unread.wav", "original timeline", "Folk", "[Verse]\nSummer"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %q", want, out.String())
		}
	}
	if _, err := os.Stat(s); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote a session: %v", err)
	}
}
