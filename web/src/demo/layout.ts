import type { PDFPageProxy } from "pdfjs-dist";

/** A piece of a page's text: where it starts and its line's foot, from the top left of the page. */
export type Piece = { text: string; x: number; y: number; width: number; height: number };

/** The page's text line by line, as pdftotext -layout has it: three spaces or more between two columns. */
export function layout(pieces: Piece[]) {
  const lines: { y: number; height: number; pieces: Piece[] }[] = [];
  for (const p of pieces.filter((o) => o.text.trim()).sort((a, b) => a.y - b.y)) {
    const line = lines.at(-1);
    if (line && p.y - line.y < Math.min(line.height, p.height) / 2) line.pieces.push(p);
    else lines.push({ y: p.y, height: p.height, pieces: [p] });
  }
  let above = lines[0]?.y ?? 0;
  return lines
    .map((line) => {
      let text = "";
      let end = 0;
      for (const p of line.pieces.sort((a, b) => a.x - b.x)) {
        const gap = p.x - end;
        if (text && gap > p.height * 1.5) text += "   ";
        else if (text && gap > p.height * 0.1 && !text.endsWith(" ")) text += " ";
        text += p.text;
        end = p.x + p.width;
      }
      const far = line.y - above > line.height * 3;
      above = line.y;
      return (far ? "\n" : "") + text.trim();
    })
    .join("\n");
}

/** The text a PDF's page holds. */
export async function textOf(page: PDFPageProxy, lib: Pick<typeof import("pdfjs-dist"), "Util">) {
  const view = page.getViewport({ scale: 1 });
  const { items } = await page.getTextContent();
  return layout(
    items.flatMap((i) => {
      if (!("str" in i)) return [];
      const [, , , , x, y] = lib.Util.transform(view.transform, i.transform);
      return [{ text: i.str, x, y, width: i.width, height: i.height }];
    }),
  );
}
