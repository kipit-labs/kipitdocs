import { readFileSync } from "node:fs";
import type { Page } from "@playwright/test";

import { expect, home, navTo, test } from "./fixtures";

const file = (name: string) => `../internal/infrastructure/ocr/testdata/${name}`;
const link = (page: Page, name: string | RegExp) => page.getByRole("link", { name }).filter({ visible: true });

/** Adds the files with the page's button. */
async function add(page: Page, ...names: string[]) {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles(names.map(file));
}

// The whole of it, with the real reading: a photographed letter is found by a word in it, tagged, renamed, deleted.
test("a photographed letter is read, found, sorted and deleted", async ({ page, account: _ }) => {
  await expect(home(page)).toBeVisible();
  await add(page, "letter.jpg");
  await expect(link(page, /^letter/)).toBeVisible();
  await expect(page.getByText("Reading…").filter({ visible: true })).toBeHidden({ timeout: 30_000 });

  // Its first page shows, small.
  const small = page.getByRole("listitem").or(page.getByRole("row")).filter({ hasText: "letter", visible: true }).locator("img");
  await expect.poll(() => small.evaluate((img: HTMLImageElement) => img.naturalHeight)).toBe(480);

  // The list has the tags and the pages; the view picked is still there on the next visit.
  const views = page.getByRole("radiogroup", { name: "View" });
  await expect(page.getByRole("list", { name: "Documents" }).getByRole("listitem")).toHaveCount(1);
  await views.getByRole("radio", { name: "List" }).click();
  await expect(page.getByRole("list", { name: "Documents" })).toBeHidden();
  await page.reload();
  await expect(views.getByRole("radio", { name: "List" })).toBeChecked();
  await expect(link(page, /^letter/)).toBeVisible();
  await views.getByRole("radio", { name: "Grid" }).click();
  await expect(page.getByRole("list", { name: "Documents" }).getByRole("listitem")).toHaveCount(1);

  const search = page.getByLabel("Search in titles and text");
  await search.fill("no such word");
  await expect(page.getByText("No document matches")).toBeVisible();
  await search.fill("demenagement");
  await expect(page.getByText("déménagement", { exact: true }).filter({ visible: true })).toBeVisible();

  await link(page, /^letter/).click();
  await expect(page.getByRole("heading", { name: "letter", level: 1 })).toBeFocused();
  await expect(page.getByRole("img", { name: "Preview of letter" })).toBeVisible();
  await page.getByLabel("Title").fill("Water bill");
  await page.getByLabel("Title").press("Enter");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  const tag = page.getByRole("combobox", { name: "Add a tag" });
  await tag.fill("Paid");
  await tag.press("Enter");
  await tag.fill("Home");
  await tag.blur(); // typed, never picked: kept all the same
  await expect(page.getByRole("button", { name: "Remove Home" })).toBeVisible();
  await page.getByRole("button", { name: "Remove Paid" }).click();
  await expect(page.getByRole("button", { name: "Remove Paid" })).toBeHidden();
  await expect(page.getByRole("heading", { name: "Water bill", level: 1 })).toBeAttached();
  await expect(page).toHaveTitle("Water bill");

  await page.goBack();
  await expect(search).toHaveValue("demenagement");
  await search.fill("");
  // The tag and the view are side by side, the tag whole.
  const byTag = page.getByRole("combobox", { name: "Tag", exact: true });
  const [tagBox, viewBox] = [(await byTag.boundingBox())!, (await views.boundingBox())!];
  expect(viewBox.y).toBeLessThan(tagBox.y + tagBox.height);
  expect(viewBox.x).toBeGreaterThan(tagBox.x);
  expect(tagBox.width).toBeGreaterThan(150);
  await byTag.click();
  await page.getByRole("option", { name: "Home (1)" }).click();
  await link(page, /^Water bill/).click();
  await page.getByRole("button", { name: "Delete" }).click();
  await expect(home(page)).toBeVisible();
  await page.goto("/");
  await expect(page.getByText("Drop your documents here")).toBeVisible();

  await navTo(page, "Trash");
  await page.getByRole("button", { name: "Restore Water bill" }).filter({ visible: true }).click();
  await expect(page.getByText("The trash is empty")).toBeVisible();
  await navTo(page, "Documents");
  await link(page, /^Water bill/).click();
  await page.getByRole("button", { name: "Delete" }).click();
  await page.getByRole("button", { name: "Undo" }).click();
  await expect(link(page, /^Water bill/)).toBeVisible();
});

// A thumbnail that can't be had, its bucket down, leaves the kind of file it is and not a broken picture.
test.describe("thumbnails", () => {
  test.use({ serviceWorkers: "block" }); // WebKit routes nothing asked under one
  test("a document whose thumbnail fails still shows", async ({ page, account: _ }) => {
    await expect(home(page)).toBeVisible();
    await page.route("**/api/documents/*/thumb", (route) => route.fulfill({ status: 500 }));
    await add(page, "letter.jpg");
    const tile = page.getByRole("list", { name: "Documents" }).getByRole("listitem");
    const asked = page.waitForResponse("**/api/documents/*/thumb");
    await expect(tile).toContainText("letter");
    await asked;
    await expect(tile.locator("img")).toHaveCount(0);
    await expect(link(page, /^letter/)).toBeVisible();
  });
});

// One refused file doesn't stop the ones after it.
test("a file refused says why, the others are added", async ({ page, account: _ }) => {
  await expect(home(page)).toBeVisible();
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles([
    { name: "page.pdf", mimeType: "application/pdf", buffer: Buffer.from("<html>") },
    { name: "mixed.pdf", mimeType: "application/pdf", buffer: readFileSync(file("mixed.pdf")) },
  ]);
  await expect(page.getByText("page.pdf was not added")).toBeVisible();
  await expect(page.getByText("Pick a PDF, JPEG or PNG file.")).toBeVisible();
  await expect(link(page, /^mixed/)).toBeVisible();
});

// A photo named by the phone is titled by its text and tagged by a rule; what a rule can't say is sorted one by one.
test("documents are titled, tagged by rules and sorted", async ({ page, account: _ }) => {
  await navTo(page, "Automatic tags");
  await page.getByRole("button", { name: "New rule" }).click();
  await page.getByLabel("Words in the document").fill("societe des eaux");
  await page.getByLabel("Tag", { exact: true }).fill("Water");
  await page.getByRole("button", { name: "Add rule" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("“societe des eaux”")).toBeVisible();

  await navTo(page, "Documents");
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles([
    { name: "IMG_20261114_183022.jpg", mimeType: "image/jpeg", buffer: readFileSync(file("letter.jpg")) },
    { name: "Shop.jpg", mimeType: "image/jpeg", buffer: readFileSync(file("receipt.jpg")) },
    { name: "Broken.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.4 nothing") },
  ]);
  await expect(link(page, /^SOCIÉTÉ DES EAUX DE LA VALLÉE, facture d'eau/)).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Reading…").filter({ visible: true })).toHaveCount(0, { timeout: 30_000 });
  await page.getByRole("radio", { name: "List" }).click(); // the grid has no tags
  await expect(page.getByText("Water", { exact: true }).filter({ visible: true })).toBeVisible();

  // Its count is in its name.
  await page.getByRole("link", { name: /^To sort.*2 documents to sort/ }).click();
  await link(page, /^Broken/).click();
  await expect(page.getByText("To sort: 1 of 2")).toBeVisible();
  await page.getByRole("button", { name: "Leave as it is" }).click();
  await expect(page.getByRole("heading", { name: "Shop", level: 1 })).toBeFocused();
  await page.getByRole("button", { name: "Delete" }).click();
  await expect(page.getByText("Nothing to sort")).toBeVisible();
});

// Each change starts from the last one, shown yet or not: the page is drawn again a moment after a tag is added.
test("tags added faster than the page shows them are all kept", async ({ page, account: _ }) => {
  await expect(home(page)).toBeVisible();
  await add(page, "letter.jpg");
  await link(page, /^letter/).click();
  await page.getByRole("combobox", { name: "Add a tag" }).evaluate(async (el: HTMLInputElement) => {
    const value = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!;
    // Lets React and the promises go on, but no timer: what draws the new tag waits for one.
    const soon = async () => {
      for (let i = 0; i < 100; i++) await Promise.resolve();
    };
    for (const tag of ["Paid", "Home", "paid"]) {
      value.set!.call(el, tag);
      el.dispatchEvent(new InputEvent("input", { bubbles: true }));
      await soon();
      el.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
      await soon();
    }
  });
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByRole("button", { name: /^Remove / })).toHaveCount(2);
  await expect(page.getByRole("button", { name: "Remove Paid" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Remove Home" })).toBeVisible();
});
