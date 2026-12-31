import type { Page } from "@playwright/test";

import { expect, home, join, mainNav, navTo, test } from "./fixtures";
import { befriend, connected, idOf, link, pick } from "./friends";

// A space two people share, on the real server (e2e/friends.ts).

test.use({ serviceWorkers: "block" });

async function openSwitcher(page: Page) {
  await expect(mainNav(page).getByRole("link", { name: "Documents", exact: true })).toBeVisible();
  const more = mainNav(page).getByRole("button", { name: "More" });
  if (await more.isVisible()) await more.click();
  await page.getByRole("button", { name: /Switch space$/ }).click();
}

async function add(page: Page, name: string) {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add documents" }).click();
  await (await chooser).setFiles(`../internal/infrastructure/ocr/testdata/${name}`);
}

test("a space is made, a friend added, a document moved in and out, and left", async ({ page, account: _, stranger: bo, baseURL }) => {
  await join(bo, baseURL, "Bo");
  const [anaID, boID] = [await idOf(page), await idOf(bo)];
  befriend(anaID, boID);
  await connected(page, [{ id: boID, name: "Bo" }]);
  await connected(bo, [{ id: anaID, name: "Ana" }]);

  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "New space" }).click();
  await page.getByRole("dialog").getByLabel("Name").fill("Our home");
  await page.getByRole("dialog").getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Members", level: 1 })).toBeVisible();
  const invite = page.getByRole("button", { name: "Add someone" });
  await invite.click();
  await pick(page, "Add a friend", "Bo");
  await expect(invite).toBeFocused();
  const members = page.getByRole("list", { name: "Members" });
  await expect(members.getByRole("listitem")).toHaveCount(2);
  await pick(page, "What Bo can do", "Can view");
  await expect(page.getByRole("combobox", { name: "What Bo can do" })).toHaveText("Can view");
  await invite.click();
  await expect(page.getByText("All your friends are already here.")).toBeVisible();
  await page.keyboard.press("Escape");

  // A document of her own, moved in once told who will see it.
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: "My documents" }).click();
  await add(page, "letter.jpg");
  await link(page, /^letter/).click();
  await pick(page, "Move to another space", "Our home");
  const asked = page.getByRole("alertdialog", { name: "Move “letter” to Our home?" });
  await expect(asked).toContainText("Bo will see it, with its tags.");
  await asked.getByRole("button", { name: "Move" }).click();
  await expect(page).toHaveURL(/\/spaces\/\w+\/documents\/\w+$/);
  await expect(page.getByRole("region", { name: "Shared with" }).or(page.getByRole("combobox", { name: "Share with a friend" }))).toHaveCount(0);

  // Bo, a viewer, looks and changes nothing.
  await openSwitcher(bo);
  await bo.getByRole("menuitem", { name: /^Our home/ }).click();
  await expect(home(bo)).toBeVisible();
  await expect(bo.getByRole("button", { name: "Add documents" })).toHaveCount(0);
  await expect(mainNav(bo).getByRole("link", { name: /^To sort/ })).toHaveCount(0);
  await link(bo, /^letter/).click();
  await expect(bo.getByRole("heading", { name: "letter", level: 1 })).toBeFocused();
  await expect(bo.getByRole("img", { name: "Preview of letter" })).toBeVisible();
  await expect(bo.getByLabel("Title")).toHaveCount(0);
  await expect(bo.getByRole("button", { name: "Delete" })).toHaveCount(0);

  // An editor, he adds one and deletes another, and moves none out.
  await navTo(page, "Members");
  await pick(page, "What Bo can do", "Can edit");
  await expect(page.getByRole("combobox", { name: "What Bo can do" })).toHaveText("Can edit");
  await bo.reload();
  await expect(bo.getByLabel("Title")).toBeVisible();
  await expect(bo.getByRole("combobox", { name: "Move to another space" })).toHaveCount(0);
  await navTo(bo, "Documents");
  await add(bo, "receipt.jpg");
  await expect(link(bo, /^receipt/)).toBeVisible();
  await navTo(page, "Documents");
  await expect(link(page, /^receipt/)).toBeVisible();
  await link(bo, /^receipt/).click();
  await bo.getByRole("button", { name: "Delete" }).click();
  await expect(link(bo, /^letter/)).toBeVisible();
  await expect(link(bo, /^receipt/)).toHaveCount(0);

  // Ana takes hers back; Bo's own documents were never touched. He leaves.
  await link(page, /^letter/).click();
  await pick(page, "Move to another space", "My documents");
  const back = page.getByRole("alertdialog", { name: "Move “letter” to My documents?" });
  await expect(back).toContainText("The others in Our home no longer see it.");
  await back.getByRole("button", { name: "Move" }).click();
  await expect(page).toHaveURL(/^[^/]*\/\/[^/]+\/documents\/\w+$/);
  await navTo(bo, "Settings");
  await expect(bo.getByRole("button", { name: "Delete the space" })).toHaveCount(0);
  await expect(bo.getByRole("button", { name: "Change" })).toHaveCount(0);
  await bo.getByRole("button", { name: "Leave" }).click();
  await bo.getByRole("alertdialog", { name: "Leave “Our home”?" }).getByRole("button", { name: "Leave" }).click();
  await expect(bo.getByText("Drop your documents here")).toBeVisible();

  // Added back, she takes him out. Alone in it, she renames it, then deletes it, its name typed.
  await openSwitcher(page);
  await page.getByRole("menuitem", { name: /^Our home/ }).click();
  await navTo(page, "Members");
  await expect(members.getByRole("listitem")).toHaveText([/Ana \(you\)/]);
  await invite.click();
  await pick(page, "Add a friend", "Bo");
  await expect(members.getByRole("listitem")).toHaveCount(2);
  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Remove from the space" }).click();
  await expect(members.getByRole("listitem")).toHaveCount(1);
  await navTo(page, "Settings");
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Leave" })).toHaveCount(0);
  await page.getByRole("button", { name: "Change" }).click();
  const rename = page.getByRole("dialog", { name: "Rename the space" });
  await rename.getByLabel("Name").fill("The flat");
  await rename.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("group", { name: "Name" })).toContainText("The flat");
  await page.getByRole("button", { name: "Delete the space" }).click();
  const gone = page.getByRole("alertdialog", { name: "Delete “The flat”?" });
  await gone.getByRole("textbox").fill("The flat");
  await gone.getByRole("button", { name: "Delete the space" }).click();
  await expect(link(page, /^letter/)).toBeVisible();
  for (const p of [page, bo]) await p.unrouteAll({ behavior: "ignoreErrors" });
});

test("a space one isn't in leads home", async ({ page, account: _ }) => {
  await page.goto("/spaces/01JDZ0000000000000000000ZW");
  await expect(page).toHaveURL(/\/$/);
  await expect(home(page)).toBeVisible();
});
