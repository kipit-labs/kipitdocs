// Draws the demo's papers: each one is a list of shapes and texts, made into a PDF or a photo in the visitor's browser,
// so that its dates follow today's. What is read in one is known without reading it.
import { layout } from "./layout";

type Font = "sans" | "bold" | "serif" | "mono" | "hand";
type Mark = { points: [x: number, y: number][]; color: string } | { text: string; x: number; y: number; size: number; font: Font; color: string };
type Style = { size?: number; font?: Font; color?: string; /** x is where the text ends. */ right?: boolean };

const fonts: Record<Font, { pdf: string; css: string }> = {
  sans: { pdf: "Helvetica", css: "Helvetica, Arial, sans-serif" },
  bold: { pdf: "Helvetica-Bold", css: "Helvetica, Arial, sans-serif" },
  serif: { pdf: "Times-Roman", css: "'Times New Roman', Times, serif" },
  mono: { pdf: "Courier", css: "'Courier New', Courier, monospace" },
  hand: { pdf: "Times-Roman", css: "'Bradley Hand', 'Segoe Print', 'Comic Sans MS', 'Comic Neue', cursive" }, // on photos only
};

// Helvetica's widths, from the space to ~, in thousandths of the size.
const widths = [
  278, 278, 355, 556, 556, 889, 667, 191, 333, 333, 389, 584, 278, 333, 278, 278, 556, 556, 556, 556, 556, 556, 556, 556, 556, 556, 278, 278, 584, 584, 584, 556, 1015,
  667, 667, 722, 722, 667, 611, 778, 722, 278, 500, 667, 556, 833, 722, 778, 667, 778, 722, 667, 611, 722, 667, 944, 667, 667, 611, 278, 278, 278, 469, 556, 333,
  556, 556, 500, 556, 556, 278, 556, 556, 222, 222, 500, 222, 833, 556, 556, 556, 556, 333, 500, 278, 556, 500, 722, 500, 500, 500, 334, 260, 334, 584,
];
const widthOf = (text: string, size: number, font: Font) =>
  [...text.normalize("NFD").replace(/\p{M}/gu, "")].reduce((w, c) => w + (font === "mono" ? 600 : (widths[c.charCodeAt(0) - 32] ?? 556)), 0) * (size / 1000);

/** A page being drawn, in points from its top left. */
export class Page {
  readonly marks: Mark[] = [];
  readonly width: number;
  readonly height: number;

  constructor(width = 595, height = 842) {
    this.width = width;
    this.height = height;
  }

  text(x: number, y: number, value: string, { size = 10, font = "sans", color = "#26282c", right }: Style = {}) {
    const text = value.replace(/\s/g, " "); // French amounts have narrow spaces, which these fonts lack
    this.marks.push({ text, x: right ? x - widthOf(text, size, font) : x, y, size, font, color });
    return this;
  }

  /** Lines one under the other. */
  lines(x: number, y: number, texts: string[], style: Style & { step?: number } = {}) {
    texts.forEach((t, i) => t && this.text(x, y + i * (style.step ?? (style.size ?? 10) * 1.5), t, style));
    return this;
  }

  shape(points: [number, number][], color: string) {
    this.marks.push({ points, color });
    return this;
  }

  box(x: number, y: number, w: number, h: number, color: string) {
    return this.shape([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], color);
  }

  disc(x: number, y: number, r: number, color: string) {
    return this.shape(Array.from({ length: 48 }, (_, i) => [x + r * Math.cos((i * Math.PI) / 24), y + r * Math.sin((i * Math.PI) / 24)]), color);
  }

  /** What is read on it. */
  read() {
    return layout(this.marks.flatMap((m) => ("text" in m ? [{ text: m.text, x: m.x, y: m.y, width: widthOf(m.text, m.size, m.font), height: m.size }] : [])));
  }

  paint(g: CanvasRenderingContext2D) {
    for (const m of this.marks) {
      g.fillStyle = m.color;
      if ("text" in m) {
        g.font = `${m.font === "bold" ? "bold " : ""}${m.size}px ${fonts[m.font].css}`;
        g.fillText(m.text, m.x, m.y);
      } else {
        g.beginPath();
        for (const [x, y] of m.points) g.lineTo(x, y);
        g.fill();
      }
    }
  }
}

// What WinAnsi, the encoding of a PDF's own fonts, has elsewhere than Latin-1.
const winAnsi: Record<string, string> = { "€": "\x80", "…": "\x85", "’": "\x92", "•": "\x95", "–": "\x96", "œ": "\x9c", "μ": "\xb5" };

const string = (text: string) =>
  `(${[...text].map((c) => {
    const byte = winAnsi[c] ?? c;
    if (byte.charCodeAt(0) > 255) throw new Error(`no ${c} in a PDF's own fonts`);
    return "()\\".includes(byte) ? `\\${byte}` : byte;
  }).join("")})`;

const fill = (color: string) => `${[1, 3, 5].map((i) => (parseInt(color.slice(i, i + 2), 16) / 255).toFixed(3)).join(" ")} rg`;

/** The pages as a PDF file, its text in the fonts every reader has. */
export function pdf(pages: Page[]): Uint8Array<ArrayBuffer> {
  const names = Object.keys(fonts) as Font[];
  const first = 3 + names.length; // each page, then what is on it
  const objects = [
    "<< /Type /Catalog /Pages 2 0 R >>",
    `<< /Type /Pages /Count ${pages.length} /Kids [${pages.map((_, i) => `${first + 2 * i} 0 R`).join(" ")}] >>`,
    ...names.map((n) => `<< /Type /Font /Subtype /Type1 /BaseFont /${fonts[n].pdf} /Encoding /WinAnsiEncoding >>`),
    ...pages.flatMap((p, i) => {
      const drawn = p.marks
        .map((m) =>
          "text" in m
            ? `${fill(m.color)} BT /${m.font} ${m.size} Tf ${m.x.toFixed(2)} ${(p.height - m.y).toFixed(2)} Td ${string(m.text)} Tj ET`
            : `${fill(m.color)} ${m.points.map(([x, y], n) => `${x.toFixed(2)} ${(p.height - y).toFixed(2)} ${n ? "l" : "m"}`).join(" ")} f`,
        )
        .join("\n");
      return [
        `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${p.width} ${p.height}] /Contents ${first + 2 * i + 1} 0 R /Resources << /Font << ${names.map((n, f) => `/${n} ${3 + f} 0 R`).join(" ")} >> >> >>`,
        `<< /Length ${drawn.length} >>\nstream\n${drawn}\nendstream`,
      ];
    }),
  ];
  let file = "%PDF-1.4\n";
  const offsets = objects.map((o, i) => {
    const at = file.length;
    file += `${i + 1} 0 obj\n${o}\nendobj\n`;
    return at;
  });
  const xref = file.length;
  file += `xref\n0 ${objects.length + 1}\n0000000000 65535 f \n${offsets.map((o) => `${String(o).padStart(10, "0")} 00000 n \n`).join("")}`;
  file += `trailer\n<< /Size ${objects.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`;
  return Uint8Array.from(file, (c) => c.charCodeAt(0));
}
