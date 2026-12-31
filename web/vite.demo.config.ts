import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { demo } from "@kipit-labs/kipitidy/demo-vite";
import { mergeConfig, type Plugin } from "vite";

import app from "./vite.config";

const { resolve } = createRequire(import.meta.url);
const within = (pkg: string, from = resolve) => path.dirname(from(`${pkg}/package.json`));
const tesseract = within("tesseract.js");
const core = within("tesseract.js-core", createRequire(`${tesseract}/package.json`).resolve);
const pdfjs = within("pdfjs-dist");
/** What src/demo/reader.ts reads documents with, taken by name when it runs: in the demo's read/ folder. */
const readers = [
  `${pdfjs}/legacy/build/pdf.worker.min.mjs`,
  ...readdirSync(`${pdfjs}/wasm`).filter((f) => /^(jbig2|openjpeg|qcms)/.test(f)).map((f) => `${pdfjs}/wasm/${f}`), // scans' pictures
  `${tesseract}/dist/worker.min.js`,
  ...readdirSync(core).filter((f) => f.endsWith("lstm.wasm.js")).map((f) => `${core}/${f}`), // the browser takes one
  ...["eng", "fra"].map((l) => `${within(`@tesseract.js-data/${l}`)}/4.0.0_best_int/${l}.traineddata.gz`),
];

/** Puts the readers' files beside the demo. */
const read: Plugin = {
  name: "demo-readers",
  generateBundle() {
    for (const file of readers) this.emitFile({ type: "asset", fileName: `read/${path.basename(file)}`, source: readFileSync(file) });
  },
};

export default mergeConfig(app, {
  plugins: [demo({ id: "kipitdocs", icon: "/icon.svg", light: { ink: "#0a0a0a", bar: "#3f51d9" }, dark: { ink: "#fafafa", bar: "#7d91ff" } }), read],
});
