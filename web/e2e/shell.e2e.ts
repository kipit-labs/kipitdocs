import { existsSync, readFileSync } from "node:fs";

import { expect, home, mainNav, navTo, openSettings, test, unfold } from "./fixtures";

// From 768px a sidebar (icons only until 1024px), on phones a tab bar. Each page names the tab and takes the focus to
// its heading.
test("the shell leads to every page in both layouts", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveTitle("Documents");
  // What sets the app up is folded, until opened.
  await expect(mainNav(page).getByRole("link")).toHaveText(["Documents", "To sort"]);
  if (!phone) {
    await unfold(mainNav(page));
    await expect(mainNav(page).getByRole("link")).toHaveText(["Documents", "To sort", "Automatic tags", "Trash"]);
  }
  for (const name of ["To sort", "Automatic tags", "Trash"]) {
    await navTo(page, name);
    await expect(page.getByRole("heading", { name, level: 1 })).toBeFocused();
    await expect(page).toHaveTitle(`${name}`);
  }
  await openSettings(page);
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Account");
  await navTo(page, "Documents");
  await expect(home(page)).toBeFocused();
  await expect(mainNav(page).getByRole("link", { name: "Documents", exact: true })).toHaveAttribute("aria-current", "page");
});

// The sidebar, on phones the More sheet, says which release runs and who is signed in, whose menu opens the account and
// signs out.
test("the sidebar shows the version and the user's menu", async ({ page, account, phone }) => {
  const more = async () => {
    if (phone) await mainNav(page).getByRole("button", { name: "More" }).click();
  };
  const user = page.getByRole("button", { name: /, account menu$/ });
  await expect(home(page)).toBeVisible();
  await more();
  const version = existsSync("../VERSION") ? readFileSync("../VERSION", "utf8").trim() : "dev";
  await expect(page.getByText(`v${version}`, { exact: true })).toBeVisible();
  await expect(user).toContainText(account.email);
  await user.click();
  await page.getByRole("menuitem", { name: "Account" }).click();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect(page.getByRole("dialog")).toBeHidden();
  await more();
  await user.click();
  await page.getByRole("menuitem", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/", "/to-sort", "/tag-rules", "/trash", "/settings"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The UI speaks the account's language: French, picked on the account page, follows it.
test("the app speaks French", async ({ page, account: _ }) => {
  await page.goto("/settings");
  await page.getByRole("group", { name: "Language" }).getByRole("radio", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeVisible();
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Documents", level: 1 })).toBeVisible();
  await expect(page).toHaveTitle("Documents");
  await expect(page.getByRole("button", { name: "Ajouter des documents" })).toBeVisible();
});
