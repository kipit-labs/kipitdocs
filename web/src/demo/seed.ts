// The demo's made-up papers, added through the app's own requests: the server takes their titles, dates and tags from
// their text as it does anyone's.
import i18n, { isLanguage } from "@/i18n";
import { api, request } from "@/lib/api";

import { type Page, pdf } from "./paper";
import { canvas, jpeg, known } from "./reader";
import { rules, samples } from "./samples";

const post = <T>(path: string, body: unknown) => request<T>(path, { method: "POST", body: JSON.stringify(body) });

const THUMB = 480;

/** The page as a phone takes it, on a table. */
function photo(page: Page) {
  const { c, g } = canvas(960, 1280, 1280);
  g.fillStyle = "#8a6242";
  g.fillRect(0, 0, c.width, c.height);
  for (let y = 0, i = 0; y < c.height; i++) {
    const h = 5 + ((i * 37) % 23);
    g.fillStyle = `rgb(${60 + ((i * 53) % 40)} 35 15 / ${0.08 + ((i * 29) % 12) / 100})`;
    g.fillRect(0, y, c.width, h);
    y += h + ((i * 17) % 9);
  }
  g.translate(c.width / 2, c.height / 2);
  g.rotate(-0.035);
  const scale = Math.min((c.width * 0.82) / page.width, (c.height * 0.88) / page.height);
  g.scale(scale, scale);
  g.translate(-page.width / 2, -page.height / 2);
  g.shadowColor = "rgb(0 0 0 / 0.45)";
  g.shadowBlur = 40;
  g.shadowOffsetY = 14;
  g.fillStyle = "white";
  g.fillRect(0, 0, page.width, page.height);
  g.shadowColor = "transparent";
  page.paint(g);
  // The lamp is on one side.
  g.resetTransform();
  const light = g.createLinearGradient(0, 0, c.width, c.height);
  light.addColorStop(0, "rgb(255 240 210 / 0.12)");
  light.addColorStop(1, "rgb(20 10 0 / 0.28)");
  g.fillStyle = light;
  g.fillRect(0, 0, c.width, c.height);
  return c;
}

function thumb(page: Page) {
  const { c, g, scale } = canvas(page.width, page.height, THUMB);
  g.scale(scale, scale);
  page.paint(g);
  return jpeg(c);
}

export async function seed() {
  const language = isLanguage(i18n.language) ? i18n.language : "en";
  // Made up on each visit, for an account that goes with the tab: no one could use it.
  const password = crypto.randomUUID();
  await post("/auth/setup", { setupToken: "demo", email: "nora@example.com", name: "Nora Belval", password });
  await request("/me", { method: "PATCH", body: JSON.stringify({ language }) });

  for (const [words, tag] of rules(language)) await api.addTagRule("", words, tag);
  for (const { name, pages, photo: taken } of samples(language, new Date())) {
    let bytes: Uint8Array<ArrayBuffer>;
    let small: Uint8Array<ArrayBuffer> | null;
    if (taken) {
      const c = photo(pages[0]);
      bytes = (await jpeg(c))!;
      const { c: less, g } = canvas(c.width, c.height, THUMB);
      g.drawImage(c, 0, 0, less.width, less.height);
      small = await jpeg(less);
    } else {
      bytes = pdf(pages);
      small = await thumb(pages[0]);
    }
    known.push({ bytes, reading: { text: pages.map((p) => p.read()).join("\n\n"), pages: pages.length, thumb: small } });
    await api.addDocument("", new File([bytes], name));
  }
  while ((await api.counts("")).waiting) await new Promise((resolve) => setTimeout(resolve, 20));
}
