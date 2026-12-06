import { copyFile, mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { build } from "esbuild";

const webRoot = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const repoRoot = resolve(webRoot, "..");
const assetsDir = join(repoRoot, "internal", "renderer", "assets");
await mkdir(assetsDir, { recursive: true });

await build({
  entryPoints: {
    site: join(webRoot, "src", "site.ts"),
    search: join(webRoot, "src", "search.ts"),
    graph: join(webRoot, "src", "graph.ts"),
    diagrams: join(webRoot, "src", "diagrams.ts"),
  },
  bundle: true,
  format: "iife",
  target: ["es2020"],
  outdir: assetsDir,
  entryNames: "[name]",
  minify: true,
  legalComments: "inline",
});
await copyFile(join(webRoot, "src", "site.css"), join(assetsDir, "site.css"));

const katexFonts = join(webRoot, "node_modules", "katex", "dist", "fonts");
const targetFonts = join(assetsDir, "fonts");
await mkdir(targetFonts, { recursive: true });
for (const name of await readdir(katexFonts)) {
  if (/\.woff2?$/.test(name)) await copyFile(join(katexFonts, name), join(targetFonts, name));
}
await copyFile(join(webRoot, "node_modules", "katex", "dist", "katex.min.css"), join(assetsDir, "katex.min.css"));

const lock = JSON.parse(await readFile(join(webRoot, "package-lock.json"), "utf8"));
const packages = new Map();
for (const [key, metadata] of Object.entries(lock.packages ?? {})) {
  if (!key.startsWith("node_modules/")) continue;
  // Optional platform packages are build-time switches; none is bundled into
  // the browser assets. Skip them so notice output is identical on each host.
  if (metadata.optional) continue;
  const packagePath = join(webRoot, key);
  let manifest;
  try { manifest = JSON.parse(await readFile(join(packagePath, "package.json"), "utf8")); }
  catch {
    if (metadata.optional) continue;
    throw new Error(`locked dependency has no readable package.json: ${key}`);
  }
  const identity = `${manifest.name ?? key}@${manifest.version ?? metadata.version ?? "unknown"}`;
  if (packages.has(identity)) continue;
  const files = (await readdir(packagePath, { withFileTypes: true }))
    .filter(entry => entry.isFile() && /^(license|licence|copying|notice)(\.|$)/i.test(entry.name))
    .map(entry => entry.name).sort();
  if (!files.length) {
    if (metadata.optional) continue;
    throw new Error(`locked dependency is missing a license/notice file: ${identity}`);
  }
  const texts = [];
  for (const file of files) texts.push(`### ${file}\n\n${(await readFile(join(packagePath, file), "utf8")).trim()}\n`);
  packages.set(identity, `## ${identity}\n\nDeclared license: ${manifest.license ?? "see included license text"}\n\n${texts.join("\n")}`);
}
const notices = [
  "Third-party software notices",
  "",
  "VAW includes browser assets compiled from the dependencies listed below. This file includes the license or notice text shipped with each locked npm dependency.",
  "",
  ...[...packages.keys()].sort().map(name => packages.get(name)),
].join("\n");
await writeFile(join(assetsDir, "THIRD_PARTY_NOTICES.txt"), `${notices}\n`);
