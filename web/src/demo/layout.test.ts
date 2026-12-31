import { expect, test } from "vitest";

import { layout } from "./layout";

const at = (text: string, x: number, y: number, width = text.length * 5) => ({ text, x, y, width, height: 10 });

test("pieces of a line are put together, columns apart, wherever they come in the file", () => {
  expect(layout([at("12.00", 300, 40), at("Wa", 10, 20), at("Total", 10, 41), at("ter", 20, 20), at("bill", 40, 20)])).toBe("Water bill\nTotal   12.00");
});

test("a gap between two lines is an empty line", () => {
  expect(layout([at("Title", 10, 20), at("Text", 10, 60), at("more", 10, 75)])).toBe("Title\n\nText\nmore");
});

test("a page without text is empty", () => {
  expect(layout([])).toBe("");
  expect(layout([at("  ", 10, 10)])).toBe("");
});
