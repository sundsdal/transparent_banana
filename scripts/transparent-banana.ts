import { parseArgs } from "node:util";
import sharp from "sharp";
import fs from "fs/promises";
import path from "path";

const DEFAULT_MODEL = "gemini-nano-banana-3";

async function extractAlpha(
  whiteImageBuf: Buffer,
  blackImageBuf: Buffer,
  outputPath: string
): Promise<void> {
  console.log("Extracting alpha via difference matting...");

  const { data: dataWhite, info: meta } = await sharp(whiteImageBuf)
    .ensureAlpha()
    .raw()
    .toBuffer({ resolveWithObject: true });

  const { data: dataBlack } = await sharp(blackImageBuf)
    .resize(meta.width, meta.height)
    .ensureAlpha()
    .raw()
    .toBuffer({ resolveWithObject: true });

  if (dataWhite.length !== dataBlack.length) {
    throw new Error(
      `Size mismatch after resize: white=${dataWhite.length} black=${dataBlack.length}`
    );
  }

  const outputBuffer = Buffer.alloc(dataWhite.length);
  const bgDist = Math.sqrt(3 * 255 * 255);

  for (let i = 0; i < meta.width * meta.height; i++) {
    const offset = i * 4;

    const rW = dataWhite[offset];
    const gW = dataWhite[offset + 1];
    const bW = dataWhite[offset + 2];

    const rB = dataBlack[offset];
    const gB = dataBlack[offset + 1];
    const bB = dataBlack[offset + 2];

    const pixelDist = Math.sqrt(
      (rW - rB) ** 2 + (gW - gB) ** 2 + (bW - bB) ** 2
    );

    let alpha = Math.max(0, Math.min(1, 1 - pixelDist / bgDist));

    let rOut = 0,
      gOut = 0,
      bOut = 0;

    if (alpha > 0.01) {
      rOut = rB / alpha;
      gOut = gB / alpha;
      bOut = bB / alpha;
    }

    outputBuffer[offset] = Math.round(Math.min(255, rOut));
    outputBuffer[offset + 1] = Math.round(Math.min(255, gOut));
    outputBuffer[offset + 2] = Math.round(Math.min(255, bOut));
    outputBuffer[offset + 3] = Math.round(alpha * 255);
  }

  await sharp(outputBuffer, {
    raw: { width: meta.width, height: meta.height, channels: 4 },
  })
    .png()
    .toFile(outputPath);
}


type Part = { thought?: boolean; inlineData?: { mimeType: string; data: string } };

async function main() {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: {
      input: { type: "string", short: "i" },
      output: { type: "string", short: "o", default: "output.png" },
      model: { type: "string", short: "m", default: DEFAULT_MODEL },
      "image-size": { type: "string", default: "1K" },
      white: { type: "string" },
      black: { type: "string" },
      help: { type: "boolean", short: "h" },
    },
  });
  if (values.help) {
    console.log("Nano Banana 3 transparent PNGs (paid tier)\n" +
      "  transparent-banana.ts [-i photo.jpg] <prompt> [-o result.png] [--image-size 1K|2K|4K|8K]\n" +
      "  transparent-banana.ts --white white.png --black black.png [-o result.png] (offline)");
    return;
  }
  const { input, output, white, black, model } = values;
  if (path.extname(output).toLowerCase() !== ".png") throw new Error("Output must be a PNG");
  if (white && black) {
    await extractAlpha(await fs.readFile(white), await fs.readFile(black), output);
    return;
  }
  if (black || (input && white) || positionals.length > 1 || (!white && !positionals[0])) {
    throw new Error("Provide a prompt and optional input, or a white/black pair");
  }
  const imageSize = values["image-size"];
  if (![DEFAULT_MODEL, "nb3"].includes(model)) throw new Error("Use Nano Banana 3 (nb3)");
  if (!["1K", "2K", "4K", "8K"].includes(imageSize)) throw new Error("Invalid image size");
  const key = process.env.GEMINI_API_KEY;
  if (!key) throw new Error("GEMINI_API_KEY is required");
  const parts: (Part | { text: string })[] = [
    { text: positionals[0] ?? "Remove the white background and preserve the subject." },
  ];
  const source = input || white;
  if (source) {
    const png = await sharp(source).rotate().png().toBuffer();
    parts.push({ inlineData: { mimeType: "image/png", data: png.toString("base64") } });
  }
  const response = await fetch(
    `https://generativelanguage.googleapis.com/v1beta/models/${DEFAULT_MODEL}:generateContent`,
    {
      method: "POST",
      headers: { "x-goog-api-key": key, "Content-Type": "application/json" },
      body: JSON.stringify({
        contents: [{ role: "user", parts }],
        generationConfig: {
          responseModalities: ["IMAGE"],
          imageConfig: { background: "TRANSPARENT", imageSize },
        },
      }),
      signal: AbortSignal.timeout(300_000),
    }
  );
  if (!response.ok) throw new Error(`Gemini API returned HTTP ${response.status}`);
  const result = await response.json() as { candidates?: { content?: { parts?: Part[] } }[] };
  const image = result.candidates?.[0]?.content?.parts?.find(
    p => !p.thought && p.inlineData?.mimeType === "image/png"
  )?.inlineData;
  if (!image) throw new Error("Gemini returned no PNG");
  const data = Buffer.from(image.data, "base64");
  const png = sharp(data);
  if ((await png.metadata()).format !== "png") throw new Error("Expected a PNG");
  if ((await png.stats()).isOpaque) {
    throw new Error("Expected transparency, but every pixel is fully opaque");
  }
  await fs.writeFile(output, data);
  console.log(`Transparent PNG saved to ${output}`);
}

main().catch(err => {
  console.error("Error:", err.message);
  process.exitCode = 1;
});
