package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// Lyria 4 takes editing directions as natural language in the text input.
type musicDirection struct {
	task, duration, stem, section, window, at string
}

func (o musicOptions) hasAudio() bool {
	return o.model == defaultMusicModel && len(o.inputs) == 1
}

func (o *musicOptions) selectMusicModel(explicit bool) error {
	for _, path := range o.inputs {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".mp3", ".wav":
			if len(o.inputs) != 1 || o.model != defaultMusicModel {
				return errors.New("use one instrumental WAV or MP3 by itself with lyria-4")
			}
		default:
			mime, _, err := mediaMIME(path)
			if err != nil || !strings.HasPrefix(mime, "image/") {
				return fmt.Errorf("expected an instrumental WAV, MP3 or reference image, got %q", path)
			}
			if !explicit {
				o.model = imageMusicModel
			} else if o.model == defaultMusicModel {
				return errors.New("Lyria 4 does not accept images, use -m lyria-3.5 or -m clip")
			}
		}
	}
	if len(o.inputs) > maxMusicImages {
		return fmt.Errorf("music generation accepts up to %d reference images", maxMusicImages)
	}
	if o.model != defaultMusicModel && (o.store || o.musicDirection != (musicDirection{})) {
		return errors.New("sessions, storage and editing controls require Lyria 4 with text or instrumental audio")
	}
	return nil
}

func (d musicDirection) canOmitPrompt() bool {
	switch d.task {
	case "isolate", "remove", "add", "extend", "prepend":
		return true
	}
	return false
}

func (d musicDirection) needsTrack() bool {
	return d.task != "" && d.task != "style" || d.section != "" || d.window != ""
}

// musicTime parses seconds (optionally suffixed with s) or M:SS. Reject
// timestamps beyond Lyria's longest timeline before making a paid request.
func musicTime(s string) (int, error) {
	minutes, seconds, clock := strings.Cut(s, ":")
	if !clock {
		minutes, seconds = "0", strings.TrimSuffix(s, "s")
	}
	m, errM := strconv.ParseUint(minutes, 10, 8)
	n, errS := strconv.ParseUint(seconds, 10, 16)
	if errM != nil || errS != nil || clock && (len(seconds) != 2 || n >= 60) || m*60+n > 307 {
		return 0, fmt.Errorf("invalid music time %q, use seconds or M:SS up to 5:07", s)
	}
	return int(60*m + n), nil
}

func musicTimestamp(seconds int) string {
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func (o *musicOptions) validateDirection() error {
	stemTask := false
	switch o.task {
	case "", "edit", "extend", "prepend", "insert", "cover":
	case "style", "arrange":
		if !o.hasAudio() {
			return fmt.Errorf("--task %s needs an instrumental WAV or MP3 via -i", o.task)
		}
	case "isolate", "remove", "add", "swap":
		stemTask = true
	default:
		return fmt.Errorf("unknown music task %q, see music --help", o.task)
	}
	if stemTask != (o.stem != "") || strings.Contains(o.stem, ",") {
		return errors.New("use --stem with one layer and --task isolate, remove, add or swap")
	}
	if o.section != "" && o.window != "" {
		return errors.New("choose either --section or --range")
	}
	if (o.section != "" || o.window != "") && o.task != "" && o.task != "edit" && !stemTask {
		return errors.New("--section and --range are for localized edits or stem changes")
	}
	if o.window != "" {
		left, right, ok := strings.Cut(o.window, "-")
		start, err1 := musicTime(left)
		end, err2 := musicTime(right)
		if !ok || err1 != nil || err2 != nil || start >= end {
			return errors.New("--range needs an increasing interval such as 0:30-0:45")
		}
		o.window = musicTimestamp(start) + " to " + musicTimestamp(end)
	}
	if (o.at != "") != (o.task == "insert") {
		return errors.New("use --task insert together with --at M:SS")
	}
	if o.at != "" {
		at, err := musicTime(o.at)
		if err != nil {
			return err
		}
		o.at = musicTimestamp(at)
	}
	if o.duration != "" {
		n, err := musicTime(o.duration)
		if err != nil || n == 0 {
			return errors.New("--duration needs a positive length in seconds or M:SS")
		}
		switch o.task {
		case "extend", "prepend", "insert":
		case "", "style":
			if o.needsTrack() || n < 45 || n > 300 {
				return errors.New("use --duration 45–300 seconds for a full song or specify --task extend, prepend or insert")
			}
		default:
			return errors.New("--duration applies to a new song, extension, intro or insertion")
		}
		o.duration = strconv.Itoa(n)
	}
	return nil
}

func (d musicDirection) direct(prompt string) string {
	var instructions []string
	say := func(s string) { instructions = append(instructions, s) }
	length := ""
	if d.duration != "" {
		length = " by " + d.duration + " seconds"
		if d.task == "" || d.task == "style" {
			say("Target a total song duration of " + d.duration + " seconds.")
		}
	}
	if d.window != "" {
		say("Edit only the interval from " + d.window + ". Keep everything outside it unchanged.")
	}
	if d.section != "" {
		say("Edit only the section named " + strconv.Quote(d.section) + ". Keep all other sections unchanged.")
	}
	switch d.task {
	case "style":
		say("Compose a new song inspired by the groove and sound of the instrumental reference. Use a new arrangement and timeline.")
	case "arrange":
		say("Build an arrangement around the uploaded instrumental, keeping the recording intact on its original timeline.")
	case "edit":
		say("Edit the existing song, preserving everything except the requested changes.")
	case "cover":
		say("Restyle the existing song, preserving its melody, lyrics and structure.")
	case "extend":
		say("Extend the end of the song" + length + ". Keep the existing recording intact.")
	case "prepend", "insert":
		section := "a new section"
		if d.duration != "" {
			section = "a " + d.duration + "-second section"
		}
		if d.task == "prepend" {
			say("Prepend " + section + " before the song starts. Keep the existing recording intact.")
		} else {
			say("Insert " + section + " at " + d.at + ". Preserve the audio on both sides.")
		}
	case "isolate":
		say("Isolate only the " + d.stem + " stem.")
	case "remove":
		say("Remove the " + d.stem + " stem. Preserve all other layers.")
	case "add":
		say("Add a " + d.stem + " layer. Preserve all existing layers.")
	case "swap":
		say("Replace the " + d.stem + " stem as described below. Preserve all other layers.")
	}
	if strings.TrimSpace(prompt) != "" {
		say(strings.TrimSpace(prompt))
	}
	return strings.Join(instructions, "\n")
}
