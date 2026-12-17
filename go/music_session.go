package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
)

var musicInteractionID = regexp.MustCompile(`^[A-Za-z0-9_.-]+=*$`)

type musicSession struct {
	Kind              string `json:"kind"`
	Version           int    `json:"version"`
	Model             string `json:"model"`
	LastInteractionID string `json:"last_interaction_id"`
}

// Resolve the edit source before uploading anything. A new session can branch
// from an explicit ID, but an existing session must agree with that ID.
func (o musicOptions) resolveMusicSession() (string, error) {
	id := o.previousID
	if o.session != "" {
		data, err := os.ReadFile(o.session)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// The first successful turn will create the session.
		case err != nil:
			return "", fmt.Errorf("read music session: %w", err)
		default:
			var saved musicSession
			if err := json.Unmarshal(data, &saved); err != nil {
				return "", fmt.Errorf("decode music session: %w", err)
			}
			if saved.Kind != "music" || saved.Version != 1 || saved.Model != o.model || !musicInteractionID.MatchString(saved.LastInteractionID) {
				return "", errors.New("invalid or incompatible Lyria 4 music session")
			}
			if id != "" && id != saved.LastInteractionID {
				return "", errors.New("--previous-interaction-id conflicts with the saved session, use a new session path to branch")
			}
			id = saved.LastInteractionID
		}
	}
	if id != "" && o.hasAudio() {
		return "", errors.New("use audio input on the first turn only, or choose a new session")
	}
	if o.needsTrack() && id == "" && !o.hasAudio() {
		return "", errors.New("editing needs an existing --session, --previous-interaction-id or instrumental WAV/MP3 input")
	}
	return id, nil
}

func saveMusicSession(path, id string) error {
	s := musicSession{Kind: "music", Version: 1, Model: defaultMusicModel, LastInteractionID: id}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, append(data, '\n'), 0o600)
}
