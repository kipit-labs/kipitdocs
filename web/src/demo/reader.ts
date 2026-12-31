// Reads documents in the page, as the server's programs do elsewhere (internal/infrastructure/ocr): pdf.js in place of
// poppler, tesseract.js in place of tesseract. Both come with the first document that needs them, from the website.
import type { PDFDocumentProxy, PDFPageProxy } from "pdfjs-dist";
import type { Worker as Tesseract } from "tesseract.js";

import { toast } from "sonner";

import i18n from "@/i18n";

import { textOf } from "./layout";
import type { ToRead } from "./protocol";

/** What is read in a file, for the server (internal/infrastructure/ocr/page_js.go). */
export type Reading = { text: string; pages: number; thumb: Uint8Array<ArrayBuffer> | null };

const parts = new URL(`${import.meta.env.BASE_URL}read/`, location.origin).href; // vite.demo.config.ts puts them there

// As internal/infrastructure/ocr/ocr.go has them.
const PAGE_SIDE = 3508;
const THUMB_SIDE = 480;
const MIN_TEXT = 20;
const SURE_FROM = 70;

const count = (s: string) => s.match(/[\p{L}\p{N}]/gu)?.length ?? 0;

/** Keeps what load gives, but not its failure: the next document tries again. */
function once<T>(load: () => Promise<T>) {
  let kept: Promise<T> | undefined;
  return () => (kept ??= load().catch((err) => ((kept = undefined), Promise.reject(err))));
}

const pdfjs = once(async () => {
  const lib = await import("pdfjs-dist/legacy/build/pdf.mjs");
  lib.GlobalWorkerOptions.workerSrc = `${parts}pdf.worker.min.mjs`;
  return lib;
});

const tesseract = once(async (): Promise<Tesseract> => {
  const waiting = toast.loading(i18n.t("demo.reader"));
  try {
    const { createWorker } = await import("tesseract.js");
    return await createWorker("fra+eng", 1, {
      workerPath: `${parts}worker.min.js`, workerBlobURL: false, corePath: parts, langPath: parts, cacheMethod: "none",
    });
  } finally {
    toast.dismiss(waiting);
  }
});

/** A white canvas of a picture's shape, its longest side side at most. */
export function canvas(width: number, height: number, side: number) {
  const scale = Math.min(1, side / Math.max(width, height));
  const c = document.createElement("canvas");
  c.width = Math.max(1, Math.round(width * scale));
  c.height = Math.max(1, Math.round(height * scale));
  const g = c.getContext("2d")!;
  g.fillStyle = "white";
  g.fillRect(0, 0, c.width, c.height);
  return { c, g, scale };
}

export async function jpeg(c: HTMLCanvasElement) {
  const blob = await new Promise<Blob | null>((resolve) => c.toBlob(resolve, "image/jpeg", 0.8));
  return blob && new Uint8Array(await blob.arrayBuffer());
}

async function recognize(c: HTMLCanvasElement, layoutMode: string, threshold: string) {
  const t = await tesseract();
  await t.setParameters({ tessedit_pageseg_mode: layoutMode as never, thresholding_method: threshold } as never);
  const { data } = await t.recognize(c, {}, { text: true, blocks: true });
  let sure = 0;
  let unsure = 0;
  for (const block of data.blocks ?? [])
    for (const paragraph of block.paragraphs)
      for (const line of paragraph.lines)
        for (const word of line.words) {
          if (word.confidence >= SURE_FROM) sure += count(word.text);
          else unsure += count(word.text);
        }
  return { text: data.text.trim(), sure, unsure };
}

/** Two ways, as the server has: a page's layout, then one block of lines for what the first can't make out. */
async function readPicture(c: HTMLCanvasElement) {
  const first = await recognize(c, "3", "2");
  if (first.sure >= 100 && first.unsure * 4 < first.sure) return first.text;
  const second = await recognize(c, "6", "0");
  return second.sure - second.unsure > first.sure - first.unsure ? second.text : first.text;
}

async function draw(page: PDFPageProxy, side: number) {
  const { width, height } = page.getViewport({ scale: 1 });
  const scale = side / Math.max(width, height);
  const { c } = canvas(width * scale, height * scale, side);
  // "print" goes on in a tab left behind.
  await page.render({ canvas: c, viewport: page.getViewport({ scale }), intent: "print" }).promise;
  return c;
}

async function readPDF(bytes: Uint8Array): Promise<Reading> {
  const lib = await pdfjs();
  const loading = lib.getDocument({ data: bytes, wasmUrl: parts });
  try {
    const doc: PDFDocumentProxy = await loading.promise;
    const texts: string[] = [];
    for (let n = 1; n <= doc.numPages; n++) {
      const page = await doc.getPage(n);
      let text = await textOf(page, lib);
      if (count(text) < MIN_TEXT) {
        const read = await readPicture(await draw(page, PAGE_SIDE));
        if (count(read) > count(text)) text = read;
      }
      texts.push(text);
      page.cleanup();
    }
    // A first page that can't be drawn only leaves the document without a thumbnail.
    const thumb = await draw(await doc.getPage(1), THUMB_SIDE).then(jpeg, () => null);
    return { text: texts.join("\n\n").trim(), pages: doc.numPages, thumb };
  } finally {
    await loading.destroy();
  }
}

async function readImage(bytes: Uint8Array<ArrayBuffer>, type: string): Promise<Reading> {
  const img = new Image();
  img.src = URL.createObjectURL(new Blob([bytes], { type }));
  try {
    await img.decode(); // upright: the browser turns it as its EXIF says
    const small = (side: number) => {
      const { c, g } = canvas(img.naturalWidth, img.naturalHeight, side);
      g.drawImage(img, 0, 0, c.width, c.height);
      return c;
    };
    const thumb = await jpeg(small(THUMB_SIDE));
    return { text: await readPicture(small(PAGE_SIDE)), pages: 1, thumb };
  } finally {
    URL.revokeObjectURL(img.src);
  }
}

/** The demo's own papers, read already. */
export const known: { bytes: Uint8Array; reading: Reading }[] = [];

const same = (a: Uint8Array, b: Uint8Array) => a.length === b.length && a.every((v, i) => v === b[i]);

/** Reads what the server in the worker asks for. */
export function readFor(server: Worker) {
  server.addEventListener("message", ({ data, ports: [port] }: MessageEvent<ToRead>) => {
    if (!port) return;
    const { bytes, type } = data;
    const reading = known.find((k) => same(k.bytes, bytes))?.reading ?? (type === "application/pdf" ? readPDF(bytes) : readImage(bytes, type));
    Promise.resolve(reading).then(
      (r) => port.postMessage(r),
      (err: unknown) => {
        console.warn("reading a document", err);
        port.postMessage(String(err));
      },
    );
  });
}
