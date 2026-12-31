import { DatabaseSync } from "node:sqlite";
import type { Page } from "@playwright/test";

import { expect, home, join, navTo, test } from "./fixtures";

// Sharing between two people, on the real server. The provider here (e2e/oidc.mjs) keeps no friends: the app is told it
// is connected to a kipitid, whose answers stand in, and the friendship is put in the database as its sync would.
// cmd/kipitdocs's journeys test that side.

test.use({ serviceWorkers: "block" }); // it would answer the requests page.route changes

const link = (page: Page, name: string | RegExp) => page.getByRole("link", { name }).filter({ visible: true });

const idOf = async (page: Page): Promise<string> => (await (await page.request.get("/api/auth/state")).json()).user.id;

function befriend(...ids: [string, string]) {
  const [a, b] = ids.sort();
  const db = new DatabaseSync("e2e-data/kipitdocs.db", { timeout: 5000 });
  const now = new Date().toISOString();
  db.prepare("INSERT INTO friendships (user_a, user_b, requested_by, created_at, accepted_at) VALUES (?, ?, ?, ?, ?)").run(a, b, a, now, now);
  db.close();
}

/** Has page's app connected to a kipitid, with these friends. */
async function connected(page: Page, friends: { id: string; name: string }[]) {
  await page.route("**/api/auth/state", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), account: "https://id.example.com/account" } });
  });
  await page.route("**/api/social/connections", (route) => route.fulfill({ json: { friends, incoming: [], outgoing: [] } }));
  await page.route("**/api/social/blocks", (route) => route.fulfill({ json: [] }));
  await page.reload();
  await expect(home(page)).toBeVisible();
}

async function pick(page: Page, field: string, option: string) {
  await page.getByRole("combobox", { name: field }).click();
  await page.getByRole("option", { name: option }).click();
}

test("a document is shared with a friend to view, then to edit, then no more", async ({ page, account: _, stranger: bo, baseURL }) => {
  await join(bo, baseURL, "Bo");
  const [anaID, boID] = [await idOf(page), await idOf(bo)];
  befriend(anaID, boID);
  await connected(page, [{ id: boID, name: "Bo" }]);
  await connected(bo, [{ id: anaID, name: "Ana" }]);

  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles("../internal/infrastructure/ocr/testdata/letter.jpg");
  await link(page, /^letter/).click();
  const tag = page.getByRole("combobox", { name: "Add a tag" });
  await tag.fill("Divorce");
  await tag.press("Enter");
  await expect(page.getByText("Saved", { exact: true })).toBeVisible();
  await pick(page, "Share with a friend", "Bo");
  const shares = page.getByRole("list", { name: "Shared with" });
  await expect(shares.getByRole("listitem")).toContainText("Bo");
  await expect(page.getByRole("combobox", { name: "Share with a friend" })).toBeHidden(); // no friend left

  // Bo looks at it, and can change nothing.
  await navTo(bo, "Shared with me");
  await expect(bo).toHaveTitle("Shared with me · kipitdocs");
  await expect(bo.getByRole("listitem").filter({ hasText: "letter" })).toContainText("Shared by Ana");
  await link(bo, /^letter/).click();
  await expect(bo.getByRole("heading", { name: "letter", level: 1 })).toBeFocused();
  await expect(bo.getByText("Shared by Ana")).toBeVisible();
  await expect(bo.getByRole("img", { name: "Preview of letter" })).toBeVisible();
  await expect(bo.getByLabel("Title")).toHaveCount(0);
  await expect(bo.getByRole("button", { name: "Delete" })).toHaveCount(0);

  // As an editor he renames it; Ana's tags don't show.
  await pick(page, "What Bo can do", "Can edit");
  await expect(page.getByRole("combobox", { name: "What Bo can do" })).toHaveText("Can edit");
  await bo.reload();
  await bo.getByLabel("Title").fill("Moving out");
  await bo.getByLabel("Title").press("Enter");
  await expect(bo.getByText("Saved", { exact: true })).toBeVisible();
  await expect(bo.getByRole("combobox", { name: "Add a tag" })).toHaveCount(0);
  await expect(bo.getByText("Divorce")).toHaveCount(0);
  await page.reload();
  await expect(page.getByLabel("Title")).toHaveValue("Moving out");
  await expect(page.getByRole("button", { name: "Remove Divorce" })).toBeVisible();

  await page.getByRole("button", { name: "Stop sharing with Bo" }).click();
  await expect(shares).toBeHidden();
  await bo.reload();
  await expect(bo.getByRole("heading", { name: "This document does not exist anymore." }).first()).toBeAttached();
  await navTo(bo, "Shared with me");
  await expect(bo.getByText("Nothing is shared with you")).toBeVisible();
  for (const p of [page, bo]) await p.unrouteAll({ behavior: "ignoreErrors" });
});

test("without friends, sharing leads to adding some; without kipitid there is none", async ({ page, account: _ }) => {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles("../internal/infrastructure/ocr/testdata/letter.jpg");
  await link(page, /^letter/).click();
  await expect(page.getByRole("combobox", { name: "Add a tag" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Add friends" })).toHaveCount(0);
  await page.goto("/friends");
  await expect(home(page)).toBeVisible();

  await connected(page, []);
  await link(page, /^letter/).click();
  await page.getByRole("link", { name: "Add friends" }).click();
  await expect(page.getByRole("heading", { name: "Friends", level: 1 })).toBeFocused();
  const own = await page.getByText(/\/friends\/\w{26}$/).innerText();
  await page.getByLabel("Their link").fill(own);
  await expect(page.getByText("This is your own link: send it to a friend.")).toBeVisible();
  await page.unrouteAll({ behavior: "ignoreErrors" });
});
