import { getDocument, Util } from "pdfjs-dist/legacy/build/pdf.mjs";
import { expect, test } from "vitest";

import { textOf } from "./layout";
import { pdf } from "./paper";
import { rules, samples } from "./samples";

// The first of a month, and of a year: nothing is dated later, or missing.
const now = new Date(2027, 0, 1, 9);

test.each(["en", "fr"] as const)("what the demo says it read in its papers is what a reader finds in their PDF (%s)", async (lang) => {
  for (const { name, pages, photo } of samples(lang, now)) {
    if (photo) continue;
    const loading = getDocument({ data: pdf(pages), verbosity: 0 });
    const doc = await loading.promise;
    expect(doc.numPages, name).toBe(pages.length);
    for (const [i, page] of pages.entries()) expect(await textOf(await doc.getPage(i + 1), { Util }), name).toBe(page.read());
    await loading.destroy();
  }
});

test.each(["en", "fr"] as const)("every rule has a paper with its words (%s)", (lang) => {
  const plain = (s: string) => s.toLowerCase().normalize("NFD").replace(/\p{M}/gu, "");
  const texts = samples(lang, now).map((s) => plain(s.pages.map((p) => p.read()).join("\n")));
  for (const [words] of rules(lang)) expect(texts.some((t) => t.includes(plain(words))), words).toBe(true);
});
