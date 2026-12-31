import { expect, test } from "@playwright/test";

const testdata = "../internal/infrastructure/ocr/testdata/";

let errors: string[];
let away: string[];
test.beforeEach(({ page, baseURL }) => {
  errors = [];
  away = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (!r.url().startsWith(new URL(baseURL!).origin) && !/^(blob|data):/.test(r.url())) away.push(r.url());
  });
});
test.afterEach(() => {
  expect(errors, "uncaught errors in the page").toEqual([]);
  expect(away, "requests to somewhere else").toEqual([]);
});

test("opens signed in with papers read, tagged and dated, in the language asked for", async ({ page }) => {
  const read: string[] = [];
  page.on("request", (r) => r.url().includes("/read/") && read.push(r.url()));
  await page.goto("?lang=fr");
  await expect(page.getByRole("link", { name: "Eaux du Vallon, Facture 48-120" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Démo avec des papiers inventés.")).toBeVisible();
  await page.getByLabel("Chercher dans les titres").fill("chaudiere");
  await expect(page.getByRole("list", { name: "Documents" }).getByRole("link")).toHaveCount(3);
  expect(read, "programs that read, fetched for papers read already").toEqual([]);
});

test("shows how far it is while it downloads, and says when it can't start", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Playwright can't hold a worker's request in WebKit");
  await page.route("**/server-*.bin", (route) => route.abort());
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeHidden();
  await page.unroute("**/server-*.bin");
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/server-*.bin", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("?lang=en");
  await expect(page.getByText("Getting the demo ready…")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeVisible();
  release();
  await expect(page.getByRole("link", { name: "MALOU GROCERY" })).toBeVisible({ timeout: 30_000 });
});

test("a paper opens with its file and the text read in it", async ({ page, isMobile }) => {
  await page.goto("?lang=en");
  await page.getByRole("link", { name: "Northfield Water Company, Invoice 48-120" }).click({ timeout: 30_000 });
  await expect(page.getByText("Drinking water, 47 m³")).toBeVisible();
  await expect(page.getByText("Water", { exact: true })).toBeVisible();
  if (!isMobile) await expect(page.getByTitle("Preview of Northfield Water Company, Invoice 48-120")).toHaveAttribute("src", /^blob:/);
  const download = page.waitForEvent("download");
  await page.getByRole("link", { name: "Download" }).click();
  expect((await download).suggestedFilename()).toMatch(/^Northfield.Water.Company.*\.pdf$/);
  expect(await (await download).failure()).toBeNull();
});

test("a visitor's photo and PDF are read, in the browser", async ({ page }) => {
  await page.goto("?lang=en");
  await expect(page.getByRole("button", { name: "Add documents" })).toBeVisible({ timeout: 30_000 });
  // As the server's own test has them: a letter photographed askew, and a PDF of a typed page and a scanned one.
  await page.locator("input[type=file]").setInputFiles([`${testdata}letter.jpg`, `${testdata}mixed.pdf`]);
  const search = page.getByLabel("Search in titles and text");
  await search.fill("déménagement");
  await expect(page.getByRole("list", { name: "Documents" }).getByRole("link")).toHaveCount(2, { timeout: 60_000 });
  await search.fill("typed page");
  await expect(page.getByRole("list", { name: "Documents" }).getByRole("link", { name: "mixed" })).toBeVisible();
});

test("a picture opens in a tab of its own, and the account says what the demo lacks", async ({ page }) => {
  await page.goto("?lang=en");
  await page.getByRole("link", { name: "MALOU GROCERY" }).click({ timeout: 30_000 });
  const tab = page.waitForEvent("popup");
  await page.getByRole("link", { name: "Open", exact: true }).click();
  await expect(await tab).toHaveURL(/^blob:/);
  await page.goto("settings");
  await expect(page.getByText("In this demo, the account goes with the tab")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Not in the demo: a passkey would stay")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
});

test("what can't be read says so", async ({ page }) => {
  await page.goto("?lang=en");
  await expect(page.getByRole("button", { name: "Add documents" })).toBeVisible({ timeout: 30_000 });
  await page.locator("input[type=file]").setInputFiles({ name: "broken.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7\nnot really") });
  await expect(page.getByText("Not readable")).toBeVisible({ timeout: 30_000 });
});

test("an address of the app opens after a first visit", async ({ page }) => {
  await page.goto("?lang=en");
  // The page's requests are answered: WebKit makes an error of one cut short by leaving.
  await expect(page.getByRole("link", { name: "MALOU GROCERY" })).toBeVisible({ timeout: 30_000 });
  await expect(page.getByRole("combobox", { name: "Tag" })).toBeVisible();
  await page.goto("to-sort");
  await expect(page.getByRole("link", { name: "Notes from the garage" })).toBeVisible({ timeout: 30_000 });
});

test("the website leads to it", async ({ page }) => {
  await page.goto("/kipitdocs/fr/");
  await page.getByRole("link", { name: "Essayer la démo" }).filter({ visible: true }).first().click();
  await expect(page.getByText("Démo avec des papiers inventés.")).toBeVisible({ timeout: 30_000 });
});
