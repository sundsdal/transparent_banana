# generate_media

Generate images, videos, speech, and music via Gemini. The Go CLI is a fast, standalone binary with no runtime dependencies. Use `generate_media image` to create PNG, JPEG or layered SVG images, or omit `image` for a bare prompt. Image mode accepts PNG, JPEG, GIF, WebP, HEIC, HEIF, PDF, and video inputs and supports native PNG transparency. Use `generate_media video` to create an MP4 with Gemini Omni from a prompt, images, or uploaded video. Use `generate_media tts` for text to speech with Gemini 3.8 Flash TTS and Flash-Lite TTS. Use `generate_media music` to generate and edit songs with Lyria 4 or create short clips with Lyria 3 Clip.

## Nano Banana 3

Image commands and batch submission use [Nano Banana 3](https://blog.google/innovation-and-ai/models-and-research/gemini-models/nano-banana-3/) (`gemini-nano-banana-3`, alias `nb3`). This model requires a [paid Gemini API project](https://ai.google.dev/gemini-api/docs/pricing#gemini-nano-banana-3). Remove older image model flags and `--save-intermediates` from existing commands. Start a new session file for Nano Banana 3. To continue work from an older model, pass its last output with `-i`.

`--transparent` requests an RGBA PNG in one generation call. You can edit the result with the same flag and `--session`. Without a background flag, the model chooses the background for PNGs. JPEG output always requests an opaque background.

The CLI rejects fully opaque results for `--transparent` and foreground layers. Each layer must match the background dimensions. Use `--response-json result.json` to keep the raw Gemini response even if validation fails. In that case the CLI leaves the image outputs and session untouched.

```bash
generate_media image "A blue glass teapot" --transparent --session pot.json -o pot.png
generate_media image "Change the handle to #207A56" --transparent --session pot.json -o green.png
generate_media image -i shelf.jpg "Isolate the red vase in its original position" --transparent -o vase.png
generate_media image -i poster.png --layers 3 "Background, illustration, then lettering" -o layer.png
generate_media image -i room.png --mask wall.png "Paint the wall pale green" -o room-edited.png
generate_media image "Jazz festival poster with editable lettering" -o poster.svg
generate_media image --upscale -i draft.png --image-size 4K -o enlarged.png
```

- **Layers**. Name the layers in stacking order. The CLI requests a full-canvas inpainted background followed by transparent foreground layers. The example saves `layer.png`, `layer-2.png` and `layer-3.png`. Match the source aspect ratio when specifying `--aspect`.
- **Masked edits**. Supply a black-and-white PNG matching the oriented input dimensions. White areas change and black areas stay fixed. Use an input from 512×512 through the 2K tier.
- **SVG**. A lowercase `.svg` output requests an editable SVG and a same-stem PNG preview. Choose a new stem to keep existing files. Inspect generated SVGs before embedding them in web pages.
- **Upscaling**. Supply 1–14 images without a prompt or aspect ratio. The default target is 2K. For 8K, use at least a 2K-tier source. First upscale smaller sources to 2K. Upscaling and SVG generation run without search or session history.
- **Depth and segmentation**. Use a prompt such as `generate_media image -i street.png "Produce a pixel-aligned surface normal map" -o normals.png`. See the [image generation guide](https://ai.google.dev/gemini-api/docs/image-generation) for map conventions, size constraints and more examples.

## Go CLI

Requires Go 1.23 or later. The CLI is built on [Cobra](https://github.com/spf13/cobra); the first build downloads it.

```bash
export GEMINI_API_KEY="your-key"
./build.sh
./dist/generate_media image "a cat with a hat"
```

Run `./build.sh` again after changing Go source files. It builds the Go CLI at `dist/generate_media` and retains `dist/generate` and `dist/nanobanana` aliases for existing callers. `./go/build.sh` remains available when you only need its standalone output at `go/dist/generate_media`; that directory also gets both aliases. To put the new command on your PATH:

```bash
mkdir -p "$HOME/.local/bin"
ln -s "$PWD/dist/generate_media" "$HOME/.local/bin/generate_media"
```

To bake an API key from `.env` into the binary, put this in the repository's `.env` (or `go/.env`):

```dotenv
GEMINI_API_KEY="your-key"
```

Then run `./build.sh`. The resulting `dist/generate_media` runs without `.env` or an API key environment variable on the destination machine.

Build-time precedence is `NANOBANANA_BUNDLE_KEY` from the environment, then `GEMINI_API_KEY` from the environment, then the first existing file of `go/.env` and the repository `.env`. Within that file, `NANOBANANA_BUNDLE_KEY` takes priority over `GEMINI_API_KEY`. Quoted values, comments, and `export KEY=...` are supported; values are read literally without shell execution. `.env` files are ignored by Git.

You can also supply the key directly through the build environment:

```bash
NANOBANANA_BUNDLE_KEY="your-key" ./build.sh
```

`GEMINI_API_KEY` takes priority at runtime. The build writes the bundled key only to a temporary generated Go source file, which is removed after the build.

## Usage

| Media | Command | Default output |
|---|---|---|
| Image | `generate_media image "a cat with a hat"` | `output.png` |
| Video | `generate_media video "a cat waving"` | `output.mp4` |
| Speech | `generate_media tts "Have a wonderful day!"` | `output.wav` |
| Music | `generate_media music "an upbeat synth-pop song"` | `output.mp3` |

For images, `generate_media "a cat with a hat"` is shorthand. Run
`generate_media image --help`, `generate_media video --help`,
`generate_media tts --help`, or `generate_media music --help` for options.
If you run the binary from the repository, use `./dist/generate_media` in place of `generate_media`.

```bash
./dist/generate_media image "a glass vase" -o vase.png --transparent    # transparent PNG (one generation call)
./dist/generate_media image "a phone wallpaper" -a 9:16 --image-size 8K # portrait in 8K
./dist/generate_media image -i photo.jpg "remove the background"        # edit an image
./dist/generate_media image -i photo.jpg "the vase" --transparent       # extract with transparency
./dist/generate_media image -i a.png,b.png "combine into one scene"     # multiple input images
./dist/generate_media video "a cat waving" --duration 15                # 15-second video → output.mp4
./dist/generate_media video -i photo.jpg "make this scene move" -a 16:9 --resolution 720p -o scene.mp4
./dist/generate_media video --first-frame start.png --last-frame end.png "pan from sunrise to dusk" -o transition.mp4
./dist/generate_media video -i source.mp4 "make the lighting warmer" --task edit -o warm.mp4
./dist/generate_media video -i source.mp4,character.png "continue with this character" --task extend -o extended.mp4
./dist/generate_media video --session clip.json "a cat waves" -o cat.mp4
./dist/generate_media video --session clip.json "make the cat orange" -o orange-cat.mp4
./dist/generate_media video --session clip.json "continue the action" --task extend -o longer-cat.mp4
./dist/generate_media image "a city at dusk" --image-size 4K --thinking high --search both --text
./dist/generate_media image "continue the composition" --session scene.json -i sketch.png
```

Options can go before or after the prompt. Run `generate_media --help` for all commands, `generate_media --version` for the build version, and `generate_media completion zsh` (or `bash`, `fish`, `powershell`) for a shell completion script. If a bare prompt matches a command name or starts with a dash, put it after `--`, as in `generate_media -- video`. Usage errors exit with status 2. Failed generations and API errors exit with status 1.

Video uses Gemini Omni 1.2 Flash by default, with synchronized speech, music, and sound effects described in the prompt. The default aspect ratio is `16:9` and the default resolution is `720p`. Use `--aspect 9:16` for portrait video. Set `--duration` to a whole number from 3 to 15 seconds for generation or editing. First-and-last-frame interpolation, extension, and Omni 1.1 support 3 to 10 seconds per turn. Omni infers the task from the prompt and inputs when you omit `--task`. Video mode accepts image and video inputs through `-i`. [Gemini Omni guide](https://ai.google.dev/gemini-api/docs/omni)

`--first-frame` and `--last-frame` send the starting and ending images before any `-i` references. The ending frame requires a starting frame. The CLI describes frame roles in the prompt for Omni 1.2 and uses structured role declarations for Omni 1.1. In Omni 1.2, edit and extension use one input video or a previous interaction as the source, with optional reference images.

Video `--session` creates or resumes a separate JSON session containing the model and last stored interaction ID. Existing sessions keep their original model when you omit `--model`. Keep the same session path and use a different `-o` path to retain older outputs. Use `--previous-interaction-id` to continue a stored interaction directly. When you also pass a session file, the ID must match the last stored interaction unless the session is new. Sessions, direct continuations, streams, and background jobs store interactions server-side. Interaction history can expire. Specify `--aspect`, `--resolution`, `--duration`, and `--task` on each turn as needed. Use `--response-json` to save the raw video API response.

Use `--stream` to see progress during generation or retrieval. When combined with `--response-json`, the CLI saves the server's events as a JSON array. Use `--background` to submit a job and print its interaction ID. Retrieve the result with `generate_media video --get-interaction-id ID -o clip.mp4`, or cancel a running job with `generate_media video --cancel-interaction-id ID`. Gemini API requests use URI delivery by default. Use `--delivery inline` to receive the video in the response.

On the Gemini API, a new video can use up to six image references and three video references. Clips longer than 10 seconds can use one video reference. Each video reference can be up to three seconds long. Extension can produce up to 30 seconds total. Google applies regional restrictions to editing or extending uploaded videos. [Gemini Omni limitations](https://ai.google.dev/gemini-api/docs/omni#limitations)

### Gemini Omni on Google Cloud

Use `--vertex-project PROJECT` with a project that has the Vertex AI API enabled. Authenticate with `gcloud auth login` or supply `GOOGLE_CLOUD_ACCESS_TOKEN`. Pass the same project when resuming a session or retrieving a job. Cloud input media can be local files within the inline request budget or `gs://` object URIs. Cloud responses default to inline delivery. Set `--gcs-output gs://bucket/prefix/` for URI delivery and the CLI will download the resulting MP4 from Cloud Storage. [Google Cloud video guide](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/video/overview)

```bash
./dist/generate_media video --vertex-project my-project --seed 42 --label team=media \
  --duration 15 --resolution 720p --session clip.json "A paper boat drifting down a stream"
./dist/generate_media video --vertex-project my-project --task upscale --session clip.json \
  --resolution 4k --gcs-output gs://my-bucket/renders/ -o boat-4k.mp4
./dist/generate_media video --vertex-project my-project --task upscale \
  -i gs://my-bucket/draft.mp4 --resolution 1080p -o draft-1080p.mp4
```

Standalone upscaling uses a 360p or 720p input up to 15 seconds long. Choose 720p or 1080p from a 360p source, or 1080p or 4K from a 720p source. Cloud editing and extension accept up to two reference images. Use `--vertex-traffic shared` for pay-as-you-go or `--vertex-traffic dedicated` with Provisioned Throughput. [Upscaling guide](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/video/upscale-videos) [Provisioned Throughput](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/provisioned-throughput/use-provisioned-throughput)

## Options

| Flag | Description |
|---|---|
| `-i, --input <paths>` | Repeat or comma-separate inputs: images and video for either mode; PDF for image mode only |
| `-o, --output <path>` | Output file path: PNG/JPEG/SVG for images (default: `output.png`), MP4 for video (default: `output.mp4`) |
| `-m, --model <name>` | Model alias or full ID (`nb3` for images or `omni` for videos by default) |
| `-a, --aspect <ratio>` | Aspect ratio (e.g. `16:9`, `1:1`, `9:16`) |
| `--resolution <value>` | Image size `1K`/`2K`/`4K`/`8K`, or video resolution `360p`/`720p`/`1080p`/`4k` |
| `--image-size <value>` | Image size: `1K`, `2K`, `4K`, or `8K` (`--resolution` also accepts these in image mode) |
| `--thinking <level>` | Nano Banana 3 thinking: `minimal`, `medium`, or `high` |
| `--include-thoughts` | Save returned thinking text and images separately |
| `--search <mode>` | Ground images with `web`, `image`, `both`, or `none` |
| `--text` | Request text and images in image mode |
| `--session <path>` | Save or resume an image or video JSON conversation; each mode has its own format |
| `--response-json <path>` | Save the raw image or video API response |
| `--duration <seconds>` | Video length in whole seconds (`8` or `8s`), up to 15 for supported Omni 1.2 tasks |
| `--task <mode>` | Explicit video mode: `text_to_video`, `image_to_video`, `reference_to_video`, `edit`, `extend`, or `upscale` (Google Cloud) |
| `--first-frame <path>` | Starting image for video interpolation |
| `--last-frame <path>` | Ending image for video interpolation; requires `--first-frame` |
| `--previous-interaction-id <id>` | Continue a stored Omni interaction without a session file |
| `--delivery <mode>` | Receive video as `inline` data or a `uri` |
| `--stream` | Show progress during video generation or retrieval |
| `--background` | Submit video generation and print the interaction ID |
| `--get-interaction-id <id>` | Wait for an interaction and save its video |
| `--cancel-interaction-id <id>` | Cancel an in-progress video interaction |
| `--vertex-project <id>` | Use Google Cloud for video generation |
| `--vertex-traffic <mode>` | Google Cloud traffic mode, `shared` or `dedicated` |
| `--gcs-output <uri>` | Cloud Storage output prefix for URI delivery |
| `--seed <integer>` | Set the generation seed on Google Cloud |
| `--label <key=value>` | Add a Google Cloud request label (repeatable) |
| `--transparent` | Request native PNG transparency |
| `--opaque` | Force an opaque background |
| `--layers <count>` | Split one image into 3–6 PNG layers |
| `--mask <path>` | Limit edits to white areas of a PNG mask |
| `--upscale` | Enlarge images to 2K, 4K or 8K |
| `--timings` | Report API, local processing, and total time (Go CLI) |
| `-h, --help` | Show help for the command |
| `--version` | Show the build version from the top-level command |

## Models

| Alias | Model ID | |
|---|---|---|
| `nb3` | `gemini-nano-banana-3` | Nano Banana 3 (default image model) |
| `omni` | `gemini-omni-1.2-flash` | Default video model |
| `omni-1.1` | `gemini-omni-1.1-flash` | Previous video model |

Image generation saves every returned image: the first at `-o`, then `-2`, `-3`, and so on. If a response contains text or multiple images, an ordered Markdown result is saved beside the output. Search grounding creates a `-grounding.html` attribution file and prints source page URLs. Nano Banana 3 accepts up to 14 input images. Video inputs can be MP4, M4V, MPEG, MPG, MOV, AVI, FLV, WebM, WMV, or 3GP. In image mode, `--session` stores the model's original response content so later turns can reuse its thought signatures. Uploaded Files API inputs expire after 48 hours; start a new image session if its earlier video, PDF, or large-image file references have expired.

## Text to speech

`generate_media tts` uses [Gemini 3.8 TTS](https://ai.google.dev/gemini-api/docs/speech-generation) through the Interactions API with the same `GEMINI_API_KEY`.

```bash
./dist/generate_media tts "Have a wonderful day!" -v Puck -s "cheerful and friendly"      # → output.wav
./dist/generate_media tts "Wait... <short pause> did you hear that? <gasp>" -s "whispered, nervous"
./dist/generate_media tts -f chapter.txt -m flash-lite -o chapter.wav --stream --play
./dist/generate_media tts --speaker Joe=Puck --speaker Jane=Kore -o chat.wav \
  $'Joe: So the launch is Thursday |oh hmm| are we ready?\nJane (calm): We are.'
./dist/generate_media tts "Hei, hvordan går det?" --language nb-NO --format mulaw -o hei.ulaw
./dist/generate_media tts "Straight to a player" --stream -o - | ffplay -nodisp -autoexit -
```

| Alias | Model ID | |
|---|---|---|
| `flash` | `gemini-3.8-flash-tts` | Most expressive, 130+ languages (default) |
| `flash-lite` | `gemini-3.8-flash-lite-tts` | Faster and cheaper, 100+ languages |

The text is read verbatim, so put delivery instructions in `--style` rather than the text. Inside the text, use English inline tags such as `<sigh>`, `<laugh>`, `<gasp>`, `<whispering>`, `<breath>`, `<short pause>`, and `<long pause>`; capitalize a WORD for emphasis. The models detect the language automatically; `--language` is an optional hint.

| Flag | Description |
|---|---|
| `-o, --output <path>` | `.wav` (default `output.wav`), raw `.pcm`/`.raw`/`.l16`, `.ulaw`/`.mulaw`, `.alaw`, or `-` for WAV on stdout |
| `-m, --model <name>` | `flash` (default), `flash-lite`, or a full model ID |
| `-v, --voice <id>` | Prebuilt voice (default `Kore`), Extended Voice Library ID, or custom `voice_…`/`voicekey_…` |
| `-s, --style <text>` | Delivery direction, such as `"warm and enthusiastic"` |
| `-f, --file <path>` | Read the text from a file, or `-` for stdin |
| `--speaker <NAME=VOICE>` | Repeat for dialogue; lines start with `NAME:` or `NAME (style):` |
| `--per-turn` | Synthesize dialogue one turn at a time |
| `--gap <duration>` | Silence between per-turn lines (default `250ms`) |
| `--language <code>` | BCP-47 language hint |
| `--format <encoding>` | `pcm` (24 kHz 16-bit, default), `mulaw`, or `alaw` (8 kHz G.711) |
| `--seed <n>` | Sampling seed for more repeatable takes |
| `--stream` | Stream audio while it is generated; `--timings` reports time to first audio |
| `--play` | Play the saved WAV (`afplay`, `ffplay`, `paplay`, or `aplay`) |
| `--response-json <path>` | Save the raw API response (not with `--stream`) |
| `--timings` | Report API time and token usage |

Dialogue with exactly two prebuilt voices uses Gemini's native multi-speaker mode in one request, which supports overlapping reactions written in pipes (`|mm-hmm|`). More than two speakers, custom voices, or `--per-turn` synthesize each turn separately (in parallel unless streaming) and join them with `--gap` silence. Output is mono: 24 kHz for PCM and 8 kHz for μ-law and A-law. Gemini fixes these sample rates. A WAV output keeps the encoding chosen with `--format`. Requests are limited to 8,192 input tokens and 16,384 output tokens (about 11 minutes of audio).

### Voices

```bash
./dist/generate_media tts voices --builtin                     # the 30 prebuilt voices, offline
./dist/generate_media tts voices --language en-GB --gender female --search "calm narrator"
./dist/generate_media tts voice design --description "A warm, thoughtful astronomer in his late 60s with a gentle British accent" --name Astronomer
./dist/generate_media tts voice remix --base Puck --description "slightly older, measured audiobook pacing"
./dist/generate_media tts voice clone --source me.wav --consent consent.wav --name "My voice"
./dist/generate_media tts voice get voice_123 -o sample.wav
./dist/generate_media tts voice delete voice_123
```

`tts voices` searches the prebuilt voices, the Extended Voice Library of more than 2,000 voices, and your own voices. It accepts `--language`, `--region`, `--gender`, `--pitch`, `--type`, `--accent`, `--persona`, `--context`, `--search`, `--page-size`, `--page-token`, `--all`, and `--json`. Voice design and remix create stored `voice_…` voices and save a sample WAV. Cloning needs 10–30 seconds of clean speech plus a recording of the same adult speaker reading Google's consent statement; only clone voices you have permission to use. `--no-store` returns a temporary `voicekey_…` that expires after 7 days. Custom voices require a paid-tier project, which can store up to 200 voices; stored voices expire one year after last use. All generated speech carries a SynthID watermark.

## Music

`generate_media music` uses [Lyria 4](https://ai.google.dev/gemini-api/docs/music-generation) through the Gemini Interactions API with the same `GEMINI_API_KEY`. It requires the paid tier. Google [bills each generation and edit](https://ai.google.dev/gemini-api/docs/music-generation#billing) separately. Add `--dry-run` to preview the model, prompt and settings without a key, uploads or API calls. This preview reads prompt and lyric files, and skips media inspection.

```bash
generate_media music "Nordic folk, fiddle and soft piano, 90 BPM" --duration 2:00 --session folk.json -o folk.wav
generate_media music --session folk.json --section "Chorus" "Translate to Norwegian, keep the melody" -o chorus.wav
generate_media music --session folk.json --range 0:30-0:42 "Bring the piano forward" -o piano.wav
generate_media music --session folk.json --task extend --duration 20 "A quiet fiddle outro" -o long.wav
```

Choose a separate output path for each version you want to keep. Lyria returns a song plan and lyrics when available. Use the section names in `<output>-lyrics.txt` to target later edits. You can also give free-form editing instructions without a task flag.

| Model choice | Model ID | Inputs and output |
|---|---|---|
| `song` (default) | `lyria-4` | Text and one optional instrumental recording. About 45 seconds to 5 minutes, 48 kHz stereo MP3 or 16-bit WAV |
| Automatic with images, or `-m lyria-3.5` | `lyria-3.5` | Text and optional images. Up to about 3 minutes, 44.1 kHz MP3 or WAV |
| `clip` | `lyria-3-clip-preview` | Text and optional images. 30-second MP3 |

### Use an instrumental recording

```bash
generate_media music -i riff.wav --task style "Compose a new jazz trio piece" --duration 90 -o trio.mp3
generate_media music -i riff.wav --task arrange "Add bass and a soft vocal" --lyrics verse.txt --session band.json -o band.wav
generate_media music --session band.json --task swap --stem bass "Use an acoustic double bass" -o acoustic.wav
```

Use one [instrumental WAV or MP3](https://ai.google.dev/gemini-api/docs/music-generation#audio-reference) of 3–307 seconds on the first turn. Gemini checks duration and rejects singing, speech and humming. To edit a generated vocal track, continue its stored interaction. `style` draws on up to about 30 seconds of the reference to guide a new composition. `arrange` asks Lyria to keep the recording in place on its original timeline.

### Edit and branch

`--session` creates or resumes a local JSON file containing the model and latest interaction ID. The CLI updates it after the outputs have been written. `--store` prints an ID without requiring a session file. Start from a printed ID with `--previous-interaction-id` to explore an alternative without changing the original session.

```bash
generate_media music --previous-interaction-id "$TURN_ID" --session alt.json --task prepend --duration 12 "Rain and distant piano" -o intro.wav
generate_media music --session alt.json --task insert --at 1:10 --duration 8 "Drum break" -o break.wav
generate_media music --session alt.json --task isolate --stem vocals -o vocals.wav
```

All three options enable [Google's interaction storage](https://ai.google.dev/gemini-api/docs/music-generation#stem-edits) for up to 55 days. Other calls set `store` to false. Audio over 14 MiB uses the Files API even for a single turn. A session that depends on such an upload can only continue until the file expires after 48 hours.

The CLI turns editing flags into [prompt instructions](https://ai.google.dev/gemini-api/docs/lyria-prompt-guide#editing-prompts). Timing and musical details can vary. Each stem edit returns one stereo mix. Start from the same stored ID for each separate isolation.

| Control | How to use it |
|---|---|
| `--task edit` or `--task cover` | Describe the changes to make or a new style for the entire track |
| `--section "Verse 2"` or `--range 0:12-0:26` | Limit a change to a named section or an interval |
| `--task extend`, `prepend` or `insert` | Append, add an intro, or insert at `--at M:SS`. Use `--duration` for the added time. Keep the total within 307 seconds |
| `--task isolate`, `remove`, `add` or `swap` | Name one layer with `--stem`. For a swap, describe the replacement in the prompt |
| `--duration 90` or `--duration 1:30` | Target length of a new song, or the length of an addition |

### Other options

```bash
generate_media music -m clip "Lo-fi beat, 80 BPM, mellow Rhodes" --instrumental
generate_media music -i sunset.jpg "Ambient music inspired by this scene" --play
generate_media music -f brief.txt -o - | ffplay -nodisp -autoexit -
```

| Flag | Description |
|---|---|
| `-o, --output <path>` | `.mp3` (default `output.mp3`), `.wav`, or `-` for audio on stdout |
| `-m, --model <name>` | `song`, `clip`, or a full model ID |
| `-i, --input <paths>` | One instrumental recording, or up to 10 images (PNG, JPEG, GIF, WebP, HEIC or HEIF) within 14 MiB total. Repeat or comma-separate image paths |
| `-f, --file <path>` | Read the prompt from a file or `-` for stdin. Try a timeline with one line per section, such as `[0:00 - 0:10] Intro: soft piano` |
| `--lyrics <path>` | Read lyrics from a file or `-` for stdin. Use tags like `[Verse 1]`, `[Chorus]` and `[Bridge]` |
| `--instrumental` | Ask for a track without vocals |
| `--format <type>` | `mp3` or `wav`, defaults to the output extension |
| `--play` | Play the saved audio with `afplay`, `ffplay`, `paplay` or `aplay` |
| `--response-json <path>` | Save the raw API response including encoded audio |
| `--timings` | Report API time and token counts when available. Lyria 4 reports zero output tokens |
| `--dry-run` | Preview locally without generating or editing audio |

Keep the embedded SynthID watermark and C2PA provenance metadata when distributing Lyria 4 output.

## Batch image generation

Use [Gemini Batch API](https://ai.google.dev/gemini-api/docs/batch-api) for requests that can run asynchronously. Each JSONL line has a unique `key` and a full `GenerateContentRequest` in `request`:

```bash
printf '%s\n' '{"key":"scene-1","request":{"contents":[{"role":"user","parts":[{"text":"A mountain at dawn"}]}],"generationConfig":{"responseModalities":["IMAGE"],"imageConfig":{"aspectRatio":"16:9","imageSize":"2K"}}}}' > requests.jsonl
./dist/generate_media batch submit requests.jsonl --name mountain-scenes
./dist/generate_media batch status batches/ID
./dist/generate_media batch download batches/ID --output-dir results
./dist/generate_media batch cancel batches/ID
```

Use the batch name returned by `submit` in place of `batches/ID`. Download saves the raw results JSONL and extracts visible images and text. Run `./dist/generate_media batch --help` or `./dist/generate_media batch submit --help` for command details.

## Aspect ratios

`1:1` `1:4` `1:8` `2:3` `3:2` `3:4` `4:1` `4:3` `4:5` `5:4` `8:1` `9:16` `16:9` `21:9`

Video supports `16:9` and `9:16`.

## TypeScript CLI

The TypeScript CLI uses Node.js 20+ and generates transparent PNGs. Use `--image-size` to set the size. The offline `--white` and `--black` pair still works without an API key.

```bash
npm install
npx tsx transparent-banana.ts "a futuristic helmet" -o helmet.png
npx tsx transparent-banana.ts -i photo.jpg "the vase" -o vase.png
```

## Development

```bash
cd go
go test ./...
go vet ./...
```

Remove the root and standalone Go build outputs with `./clean.sh`.

## Python CLI

The Python CLI supports native `--transparent`, `--opaque`, and `--image-size` through 8K. Use the Go CLI for sessions, batches, layers, masks, upscaling and SVG.

```bash
uv run nanobanana "a cat with a hat"
```
