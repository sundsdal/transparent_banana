package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const musicHelp = `generate_media music — Generate and edit music with Lyria 4.

Usage: generate_media music [options] [prompt]

Start a song and edit it:
  generate_media music "Nordic folk, 90 BPM" --duration 2:00 --session song.json -o song.wav
  generate_media music --session song.json --section "Chorus" "Add harmonies" -o mix.wav
  generate_media music --session song.json --task isolate --stem vocals -o vocals.wav

Song and references:
  -m, --model <name>       song (lyria-4, paid tier), clip or a full model ID
  -i, --input <paths>      One instrumental WAV/MP3 (3–307s, no voices), or
                           up to 10 images (repeat or comma-separate)
  -f, --file <path>        Prompt file, or "-" for stdin
      --lyrics <path>      Lyrics file, or "-" for stdin. Try [Verse] and [Chorus]
      --instrumental       Request music without vocals
      --duration <time>    Seconds or M:SS for a new song (45–300s) or added time

Lyria 4 editing:
      --session <path>     Create or resume a stored song via a local JSON file
      --store              Store this turn and print its ID without a session file
      --previous-interaction-id <id>
                           Continue a stored turn or branch into a new session
      --task <name>        Optional. Lyria can also follow a free-form prompt
        style / arrange    Use -i for inspiration / preserve the input timeline
        edit / cover       Change a track / restyle the entire song
        extend / prepend   Add music at the end / beginning
        insert             Insert new music at --at M:SS
        isolate / remove / add / swap
                           Change one --stem per turn, e.g. --stem drums
      --section <name>     Limit an edit to a named section, e.g. "Verse 2"
      --range <start-end>  Limit an edit to a time span, e.g. 0:20-0:35
      --at <time>          Insertion point for --task insert
      --stem <name>        Instrument or vocal layer to change

Output:
  -o, --output <path>      MP3 (default output.mp3), WAV, or "-" for stdout
      --format <type>      mp3 or wav (default from output extension)
      --play               Play the saved audio
      --response-json <path>
                           Save the raw API response
      --timings            Report API time and token counts when available
      --dry-run            Print the planned prompt and settings without API calls
  -h, --help               Show this help

More examples:
  generate_media music -i riff.wav --task arrange "Add bass and brushed drums"
  generate_media music --session song.json --task extend --duration 20 "Piano outro" -o long.mp3
  generate_media music --session song.json --range 0:30-0:42 "Soften the drums" -o soft.mp3
  generate_media music -m clip "Lo-fi beat, 80 BPM" --instrumental
  generate_media music -i sunset.jpg "Ambient music inspired by this scene"

Lyria 4 returns 48 kHz stereo. Images select lyria-3.5 automatically unless
you specify a model. Clip uses lyria-3-clip-preview (30s, MP3 only).
Editing controls guide the prompt. Timing and musical details can vary.
Each Lyria 4 turn is billed separately. Session, store and previous-ID options
enable Google storage. Use a new -o path to keep each version. Song plans and
lyrics are saved as <output>-lyrics.txt when available.
`

type musicOptions struct {
	prompt, file, lyrics, output, model, responseJSON string
	session, previousID                               string
	store, dryRun                                     bool
	musicDirection
	inputs                                 []string
	instrumental, wav, play, timings, help bool
}

var musicValueFlags = map[string]string{
	"-o": "--output", "--output": "--output",
	"-m": "--model", "--model": "--model",
	"-i": "--input", "--input": "--input",
	"-f": "--file", "--file": "--file",
	"--lyrics": "--lyrics", "--format": "--format", "--response-json": "--response-json",
	"--session": "--session", "--previous-interaction-id": "--previous-interaction-id",
	"--task": "--task", "--duration": "--duration", "--stem": "--stem",
	"--section": "--section", "--range": "--range", "--at": "--at",
}

var musicBoolFlags = map[string]string{
	"-h": "--help", "--help": "--help", "--instrumental": "--instrumental",
	"--play": "--play", "--timings": "--timings",
	"--store": "--store", "--dry-run": "--dry-run",
}

func parseMusicArgs(args []string) (musicOptions, error) {
	o := musicOptions{output: "output.mp3", model: defaultMusicModel}
	parsed, err := parseCLI(args, musicValueFlags, musicBoolFlags)
	if err != nil {
		return o, err
	}
	if parsed.bools["--help"] {
		o.help = true
		return o, nil
	}
	o.instrumental, o.play, o.timings = parsed.bools["--instrumental"], parsed.bools["--play"], parsed.bools["--timings"]
	for flag, target := range map[string]*string{
		"--output": &o.output, "--model": &o.model, "--file": &o.file,
		"--lyrics": &o.lyrics, "--response-json": &o.responseJSON,
		"--session": &o.session, "--previous-interaction-id": &o.previousID,
		"--task": &o.task, "--duration": &o.duration, "--stem": &o.stem,
		"--section": &o.section, "--range": &o.window, "--at": &o.at,
	} {
		if parsed.has(flag) {
			*target = strings.TrimSpace(parsed.last(flag))
		}
	}
	if id, ok := musicModels[o.model]; ok {
		o.model = id
	}
	store, explicitStore := parsed.bools["--store"]
	if explicitStore && !store && (o.session != "" || o.previousID != "") {
		return o, errors.New("--store=false conflicts with --session or --previous-interaction-id")
	}
	o.store = store || o.session != "" || o.previousID != ""
	o.dryRun = parsed.bools["--dry-run"]
	if len(parsed.values["--stem"]) > 1 || len(parsed.values["--task"]) > 1 {
		return o, errors.New("specify only one task and one stem per turn")
	}
	if o.previousID != "" && !musicInteractionID.MatchString(o.previousID) {
		return o, errors.New("invalid music interaction ID")
	}
	if strings.ContainsAny(o.model, "/?# \t\n") {
		return o, errors.New("invalid model ID")
	}
	for _, value := range parsed.values["--input"] {
		for _, path := range strings.Split(value, ",") {
			path = strings.TrimSpace(path)
			if path == "" {
				return o, errors.New("input paths cannot be empty")
			}
			o.inputs = append(o.inputs, path)
		}
	}
	if err := o.selectMusicModel(parsed.has("--model")); err != nil {
		return o, err
	}

	switch {
	case o.file != "" && len(parsed.positional) > 0:
		return o, errors.New("provide the prompt either as an argument or with --file, not both")
	case len(parsed.positional) > 1 || (len(parsed.positional) == 1 && strings.TrimSpace(parsed.positional[0]) == ""):
		return o, errors.New("provide one quoted, nonempty prompt")
	case len(parsed.positional) == 1:
		o.prompt = parsed.positional[0]
	case o.file == "" && o.lyrics == "" && !o.canOmitPrompt():
		return o, errors.New("provide one quoted, nonempty prompt, --file, or --lyrics")
	}
	if o.file == "-" && o.lyrics == "-" {
		return o, errors.New("only one of --file and --lyrics can read stdin")
	}
	if o.instrumental && o.lyrics != "" {
		return o, errors.New("--instrumental cannot be combined with --lyrics")
	}

	format := ""
	if parsed.has("--format") {
		format = strings.ToLower(parsed.last("--format"))
		if format != "mp3" && format != "wav" {
			return o, fmt.Errorf("unsupported audio format %q: use mp3 or wav", parsed.last("--format"))
		}
		if !parsed.has("--output") {
			o.output = "output." + format
		}
	}
	if o.output == "-" {
		o.wav = format == "wav"
	} else {
		ext := strings.ToLower(filepath.Ext(o.output))
		if ext != ".mp3" && ext != ".wav" {
			return o, errors.New("audio output must end in .mp3 or .wav (or be -)")
		}
		if format != "" && "."+format != ext {
			return o, fmt.Errorf("--format %s conflicts with the %s output extension", format, ext)
		}
		o.wav = ext == ".wav"
	}
	if o.play && o.output == "-" {
		return o, errors.New("--play requires an output file")
	}
	if o.wav && o.model == clipMusicModel {
		return o, errors.New("Lyria 3 Clip only supports MP3 output")
	}
	if err := o.validateDirection(); err != nil {
		return o, err
	}

	// Nothing written may replace something read, or another output.
	var sources, written []string
	for _, path := range append([]string{o.file, o.lyrics}, o.inputs...) {
		if path != "-" {
			sources = append(sources, path)
		}
	}
	if o.output != "-" {
		written = append(written, o.output, musicLyricsPath(o.output))
	}
	written = append(written, o.responseJSON, o.session)
	for i, path := range written {
		if collision, err := pathsCollide(path, append(sources, written[:i]...)...); err != nil {
			return o, err
		} else if collision {
			return o, fmt.Errorf("output path %s must differ from the inputs and other outputs", path)
		}
	}
	if o.output == "-" {
		return o, nil
	}
	// Gemini may answer with the other container or with several tracks, which
	// are saved under the output name with the returned extension and -2, -3, …
	ext := filepath.Ext(o.output)
	stem := strings.TrimSuffix(o.output, ext)
	for _, path := range append(sources, o.responseJSON, o.session) {
		if path == "" {
			continue
		}
		reserved, err := pathsCollide(path, stem+".mp3", stem+".wav")
		for _, audioExt := range []string{ext, ".mp3", ".wav"} {
			if err == nil && !reserved {
				reserved, err = numberedArtifactCollision(path, stem, audioExt, 2)
			}
		}
		if err != nil {
			return o, err
		}
		if reserved {
			return o, fmt.Errorf("%s is reserved for audio: Gemini may return MP3 or WAV, or several numbered tracks", path)
		}
	}
	return o, nil
}

// musicLyricsPath is where the lyrics Lyria returns are saved.
func musicLyricsPath(output string) string {
	return strings.TrimSuffix(output, filepath.Ext(output)) + "-lyrics.txt"
}

// composeMusicPrompt keeps the lyrics separate from the production instructions.
func composeMusicPrompt(prompt, lyrics string, instrumental bool) string {
	prompt = strings.TrimSpace(prompt)
	sections := make([]string, 0, 2)
	if prompt != "" {
		sections = append(sections, prompt)
	}
	switch {
	case instrumental:
		sections = append(sections, "Instrumental only, no vocals.")
	case strings.TrimSpace(lyrics) != "":
		lead := "Use the following lyrics:"
		if prompt == "" {
			lead = "Create a song with the following lyrics:"
		}
		sections = append(sections, lead+"\n\n"+strings.TrimSpace(lyrics))
	}
	return strings.Join(sections, "\n\n")
}

func loadMusicImages(paths []string) ([]imageData, error) {
	images := make([]imageData, 0, len(paths))
	total := int64(0)
	for _, path := range paths {
		mimeType, _, err := mediaMIME(path)
		if err != nil || !strings.HasPrefix(mimeType, "image/") {
			return nil, fmt.Errorf("music input %q must be an image (PNG, JPEG, GIF, WebP, HEIC, or HEIF)", path)
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, fmt.Errorf("inspect input %q: %w", path, err)
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("input %q must be a nonempty regular file", path)
		}
		if total += info.Size(); total > maxInlineMediaBytes {
			return nil, errors.New("reference images exceed the 14 MiB request limit")
		}
		if err := validateMediaHeader(path, mimeType); err != nil {
			return nil, err
		}
		if mimeType == "image/gif" {
			// Gemini does not accept GIF; loadImage converts the first frame to PNG.
			image, err := loadImage(path)
			if err != nil {
				return nil, err
			}
			images = append(images, image)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read input %q: %w", path, err)
		}
		images = append(images, imageData{Data: data, MIMEType: mimeType})
	}
	return images, nil
}

// describeTrack summarizes saved audio. MP3 length is not reported because it
// would mean walking every frame.
func describeTrack(track musicTrack) string {
	size := fmt.Sprintf("%.1f MB", float64(len(track.Data))/1e6)
	if track.Ext == ".wav" {
		if format, samples, err := splitWAV(track.Data); err == nil {
			return fmt.Sprintf("%s, WAV %d Hz %s, %s", format.duration(int64(len(samples))).Round(100*time.Millisecond),
				format.SampleRate, map[int]string{1: "mono", 2: "stereo"}[format.Channels], size)
		}
		return "WAV, " + size
	}
	return "MP3, " + size
}

type musicGenerator interface {
	generateMusic(context.Context, musicRequest) (musicResult, error)
	prepareMusicAudio(context.Context, string) (omniInput, error)
}

// runMusic generates one track. Progress goes to log so stdout can carry audio.
func runMusic(ctx context.Context, o musicOptions, client musicGenerator, stdin io.Reader, stdout, log io.Writer) error {
	start := time.Now()
	prompt, lyrics := o.prompt, ""
	var err error
	if o.file != "" {
		if prompt, err = readTextInput(o.file, stdin); err != nil {
			return err
		}
	}
	if o.lyrics != "" {
		if lyrics, err = readTextInput(o.lyrics, stdin); err != nil {
			return err
		}
	}
	previousID, err := o.resolveMusicSession()
	if err != nil {
		return err
	}
	prompt = composeMusicPrompt(o.direct(prompt), lyrics, o.instrumental)
	if o.dryRun {
		var preview strings.Builder
		fmt.Fprintf(&preview, "Model: %s\nStore: %t\n", o.model, o.store)
		if previousID != "" {
			fmt.Fprintf(&preview, "Previous interaction: %s\n", previousID)
		}
		if len(o.inputs) > 0 {
			fmt.Fprintf(&preview, "Inputs: %q\n", o.inputs)
		}
		format := "MP3"
		if o.wav {
			format = "WAV"
		}
		fmt.Fprintf(&preview, "Output: %s (%s)\n\n%s\n", o.output, format, prompt)
		_, err := io.WriteString(stdout, preview.String())
		return err
	}
	request := musicRequest{Model: o.model, Prompt: prompt, WAV: o.wav, Store: o.store, PreviousInteractionID: previousID}
	if o.hasAudio() {
		audio, err := client.prepareMusicAudio(ctx, o.inputs[0])
		if err != nil {
			return err
		}
		if audio.URI != "" && o.store {
			fmt.Fprintln(log, "This session depends on an uploaded audio file that expires after 48 hours.")
		}
		request.Audio = &audio
	} else if len(o.inputs) != 0 {
		request.Images, err = loadMusicImages(o.inputs)
		if err != nil {
			return err
		}
	}

	fmt.Fprintf(log, "Generating music with %s...\n", o.model)
	apiStart := time.Now()
	result, err := client.generateMusic(ctx, request)
	apiTime := time.Since(apiStart)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(result.Tracks) == 0 {
		return errors.New("Gemini response did not contain audio")
	}
	if o.store && musicInteractionID.MatchString(result.InteractionID) {
		fmt.Fprintf(log, "Interaction ID: %s\n", result.InteractionID)
	}

	var saved []string
	if o.output == "-" {
		if _, err := stdout.Write(result.Tracks[0].Data); err != nil {
			return fmt.Errorf("write audio: %w", err)
		}
		if extra := len(result.Tracks) - 1; extra > 0 {
			fmt.Fprintf(log, "Note: %d more returned track(s) were not written to stdout\n", extra)
		}
		saved = append(saved, "stdout")
	} else {
		for i, track := range result.Tracks {
			path := numberedImagePath(o.output, i+1)
			// Keep the audio even if Gemini ignored the requested container.
			// parseMusicArgs reserved these names against inputs and outputs.
			if ext := filepath.Ext(path); !strings.EqualFold(ext, track.Ext) {
				path = strings.TrimSuffix(path, ext) + track.Ext
				fmt.Fprintf(log, "Note: Gemini returned %s audio; saving to %s\n", strings.ToUpper(track.Ext[1:]), path)
			}
			if err := atomicWriteFile(path, track.Data, 0o644); err != nil {
				return err
			}
			saved = append(saved, path)
		}
	}
	lyricsPath := ""
	if text := strings.TrimSpace(strings.Join(result.Text, "\n\n")); o.output != "-" && text != "" && text != instrumentalMarker {
		lyricsPath = musicLyricsPath(o.output)
		if err := atomicWriteFile(lyricsPath, []byte(text+"\n"), 0o644); err != nil {
			return err
		}
	}
	if o.responseJSON != "" {
		if err := atomicWriteFile(o.responseJSON, result.Raw, 0o600); err != nil {
			return fmt.Errorf("save response JSON: %w", err)
		}
	}
	if o.store {
		if !musicInteractionID.MatchString(result.InteractionID) {
			return errors.New("audio saved but Gemini returned no valid music interaction ID, session unchanged")
		}
		if o.session != "" {
			if err := saveMusicSession(o.session, result.InteractionID); err != nil {
				return fmt.Errorf("save music session: %w", err)
			}
		}
	}

	for i, path := range saved {
		fmt.Fprintf(log, "Done! Audio saved to: %s (%s)\n", path, describeTrack(result.Tracks[i]))
	}
	if lyricsPath != "" {
		fmt.Fprintf(log, "Lyrics saved to: %s\n", lyricsPath)
	}
	if o.responseJSON != "" {
		fmt.Fprintf(log, "Response JSON saved to: %s\n", o.responseJSON)
	}
	if o.timings {
		total := time.Since(start)
		fmt.Fprintf(log, "Timing: API %s, local %s, total %s\n", apiTime.Round(time.Millisecond), (total - apiTime).Round(time.Millisecond), total.Round(time.Millisecond))
		if result.Usage.TotalInputTokens > 0 || result.Usage.TotalOutputTokens > 0 {
			fmt.Fprintf(log, "Tokens: %d input, %d output\n", result.Usage.TotalInputTokens, result.Usage.TotalOutputTokens)
		}
	}
	if o.play {
		return playAudio(ctx, saved[0], log)
	}
	return nil
}

// newMusicCmd builds "generate_media music [options] <prompt>".
func newMusicCmd(client func() *geminiClient, stdin io.Reader) *cobra.Command {
	return newParsedCmd("music [options] [prompt]", "Generate and edit songs with Lyria 4", musicHelp, musicValueFlags, musicBoolFlags,
		func(cmd *cobra.Command, args []string) error {
			return runMusicCommand(cmd.Context(), args, client(), stdin, cmd.OutOrStdout(), cmd.ErrOrStderr())
		})
}

// runMusicCommand handles the arguments of "generate_media music".
func runMusicCommand(ctx context.Context, args []string, client *geminiClient, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		_, err := io.WriteString(stdout, musicHelp)
		return err
	}
	o, err := parseMusicArgs(args)
	if err != nil {
		return usageError{err}
	}
	if o.help {
		_, err := io.WriteString(stdout, musicHelp)
		return err
	}
	if !o.dryRun {
		if err := requireAPIKey(client); err != nil {
			return err
		}
	}
	log := stdout
	if o.output == "-" {
		log = stderr
	}
	return runMusic(ctx, o, client, stdin, stdout, log)
}
