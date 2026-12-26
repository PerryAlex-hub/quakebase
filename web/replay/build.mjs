import { readFile, writeFile } from "node:fs/promises";
import { build } from "esbuild";

const { outputFiles } = await build({
  entryPoints: ["src/main.ts"],
  bundle: true,
  format: "iife",
  target: "es2022",
  charset: "utf8",
  write: false,
});
const html = await readFile("src/index.html", "utf8");
const css = await readFile("src/style.css", "utf8");
const page = html
  .replace("/* style */", () => css.trim())
  .replace("/* script */", () => outputFiles[0].text.trim());
await writeFile("../../internal/replay/page.html", page);
