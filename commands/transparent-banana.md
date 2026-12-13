---
description: Generate a transparent PNG using Nano Banana 3
allowed-tools: Bash(*), Read, Glob, AskUserQuestion
---

You are helping the user generate a transparent PNG image using the transparent-banana tool. Use Nano Banana 3 (`gemini-nano-banana-3`) for native RGBA PNG output in one generation request. This requires paid Gemini API access.

## Setup check

First, check if dependencies are installed:

```
!`test -d ${CLAUDE_PLUGIN_ROOT}/scripts/node_modules && echo "DEPS_INSTALLED" || echo "DEPS_MISSING"`
```

If DEPS_MISSING, install them:
```bash
cd ${CLAUDE_PLUGIN_ROOT}/scripts && npm install
```

Then check for the API key (needed for generate and extract modes):
```
!`test -n "$GEMINI_API_KEY" && echo "KEY_SET" || echo "KEY_MISSING"`
```

## Determine mode

There are three modes. If the user provided arguments via `$ARGUMENTS`, use those to determine the mode. Otherwise, ask the user using AskUserQuestion:

**Mode 1 - Generate**: Create a new image from a text prompt. Requires GEMINI_API_KEY.
**Mode 2 - Extract**: Isolate an object from an existing image. Requires GEMINI_API_KEY and an input image path.
**Mode 3 - Alpha only**: Combine pre-existing white-background and black-background images into a transparent PNG. No API key needed.

## Gather parameters

Based on the mode, gather the needed information conversationally:

### For Generate mode:
- **Prompt** (required): What to generate (e.g., "a futuristic helmet", "a glass vase with flowers")
- **Output path** (optional, default: output.png): Where to save the result

### For Extract mode:
- **Input image path** (required): Path to the source image
- **Prompt** (required): What object to extract (e.g., "the vase", "the person on the left")
- **Output path** (optional, default: output.png)

### For Alpha only mode:
- **White image path** (required): Path to white-background image
- **Black image path** (required): Path to black-background image
- **Output path** (optional, default: output.png)

## Execute

Build and run the command. The script is at `${CLAUDE_PLUGIN_ROOT}/scripts/transparent-banana.ts`.

Example commands:

```bash
# Generate mode
cd ${CLAUDE_PLUGIN_ROOT}/scripts && npx tsx transparent-banana.ts "a futuristic helmet" -o /path/to/output.png

# Generate a 4K PNG
cd ${CLAUDE_PLUGIN_ROOT}/scripts && npx tsx transparent-banana.ts "a glass vase" -o /path/to/output.png --image-size 4K

# Extract mode
cd ${CLAUDE_PLUGIN_ROOT}/scripts && npx tsx transparent-banana.ts -i /path/to/photo.jpg "Isolate the vase" -o /path/to/output.png

# Alpha only mode
cd ${CLAUDE_PLUGIN_ROOT}/scripts && npx tsx transparent-banana.ts --white /path/to/white.png --black /path/to/black.png -o /path/to/output.png
```

Important:
- Always use absolute paths for input/output files (resolve relative to the user's working directory)
- The script must be run from `${CLAUDE_PLUGIN_ROOT}/scripts/` so it finds its node_modules
- If GEMINI_API_KEY is missing and the user needs generate/extract mode, tell them to set it: `export GEMINI_API_KEY="your-key"`
- Use `--image-size` with `1K`, `2K`, `4K` or `8K` when requested.
- Report the output file path when done.
