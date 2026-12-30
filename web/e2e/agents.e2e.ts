import { createHash } from "node:crypto";
import type { APIRequestContext } from "@playwright/test";

import { OIDC_PORT } from "../playwright.config";
import { expect, openSettings, PASSWORD, test } from "./fixtures";

const agent = `http://localhost:${OIDC_PORT}`;
const verifier = "a-verifier-of-at-least-forty-three-characters-0123";

/** What an agent asks its person for, in the browser. */
const ask = (baseURL: string | undefined) =>
  new URLSearchParams({
    response_type: "code",
    client_id: `${agent}/agent.json`,
    redirect_uri: `${agent}/agent`,
    state: "st",
    scope: "read",
    resource: `${baseURL}/mcp`,
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
    code_challenge_method: "S256",
  });

/** The agent's token for the code the browser brought back: its own request, with no session. */
async function trade(request: APIRequestContext, baseURL: string | undefined, code: string): Promise<string> {
  const res = await request.post("/api/auth/agents/token", {
    form: {
      grant_type: "authorization_code",
      client_id: `${agent}/agent.json`,
      code,
      redirect_uri: `${agent}/agent`,
      code_verifier: verifier,
      resource: `${baseURL}/mcp`,
    },
  });
  return (await res.json()).access_token;
}

/** Has the agent holding token search the documents. */
const search = (request: APIRequestContext, token: string) =>
  request.post("/mcp", {
    headers: { Authorization: `Bearer ${token}`, Accept: "application/json, text/event-stream" },
    data: { jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "search_documents", arguments: { query: "lease" } } },
  });

// An AI agent sends its person to the app, signed out: they sign in, let it read, and later disconnect it.
test("an AI agent connects by signing in and finds a document, until disconnected", async ({ page, account, baseURL, request }) => {
  expect((await page.request.post("/api/documents?name=Lease.pdf", { data: Buffer.from("%PDF-1.7\n") })).ok()).toBeTruthy();
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

  await page.goto(`/connect-agent?${ask(baseURL)}`);
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  await expect(page.getByText("Connect Test agent to kipitdocs?")).toBeVisible();
  await expect(page.getByText(account.email)).toBeVisible();
  await expect(page.getByText(/^See your documents, their text and tags/)).toBeVisible();
  await page.getByRole("button", { name: "Allow", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Back at the agent" })).toBeVisible();
  const back = new URL(page.url()).searchParams;
  expect(back.get("state")).toBe("st");

  const token = await trade(request, baseURL, back.get("code")!);
  const { result } = await (await search(request, token)).json();
  expect(result.structuredContent.documents.map((d: { title: string }) => d.title)).toEqual(["Lease"]);

  await page.goto("/");
  await openSettings(page);
  await page.getByRole("button", { name: "Disconnect Test agent" }).click();
  await expect(page.getByRole("button", { name: "Disconnect Test agent" })).toBeHidden();
  expect((await search(request, token)).status()).toBe(401);
});
