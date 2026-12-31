import { readdirSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { defineConfig, mergeConfig, type Plugin } from "vite";

import app from "./vite.config";

const base = "/kipitdocs/demo/";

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

/** What shows while the server downloads: in the page itself, before any script. */
const start = readFileSync(path.resolve(import.meta.dirname, "src/demo/start.html"), "utf8");

/** The app's page, started by the demo, and the demo's service worker beside it. */
const demo: Plugin = {
  name: "demo",
  transformIndexHtml: {
    order: "pre",
    handler: (html) => {
      const page = html
        .replace('<div id="root"></div>', () => `<div id="root">${start}</div>`)
        .replace("/src/main.tsx", "/src/demo/main.ts")
        .replace(/\s*<link rel="manifest"[^>]*>/, "") // not to install
        .replace("<title>kipitdocs</title>", '<meta name="robots" content="noindex" />\n    <title>kipitdocs</title>');
      if (!page.includes("/src/demo/main.ts") || page.includes("manifest") || !page.includes("noindex") || !page.includes(start)) throw new Error("index.html isn't as the demo expects");
      return page;
    },
  },
  generateBundle() {
    this.emitFile({ type: "asset", fileName: "demo-sw.js", source: readFileSync(path.resolve(import.meta.dirname, "src/demo/sw.js"), "utf8") });
    for (const file of readers) this.emitFile({ type: "asset", fileName: `read/${path.basename(file)}`, source: readFileSync(file) });
  },
};

export default mergeConfig(app, defineConfig({ base, plugins: [demo], build: { target: "es2022", outDir: "pages/demo" } }));
