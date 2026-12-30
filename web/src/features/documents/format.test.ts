import { expect, it } from "vitest";

import { matches } from "./format";

it("marks each match of a snippet", () => {
  expect(matches("…la \x02facture\x03 du \x02gaz\x03")).toEqual([
    ["…la ", false],
    ["facture", true],
    [" du ", false],
    ["gaz", true],
  ]);
  expect(matches("\x02<b>\x03 plain")).toEqual([
    ["<b>", true],
    [" plain", false],
  ]);
  expect(matches("")).toEqual([]);
});
