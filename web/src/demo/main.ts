// The website's demo: the app and its server, both in this tab. Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import type { Ask } from "./protocol";
import { readFor } from "./reader";
import { seed } from "./seed";

const base = import.meta.env.BASE_URL;

/** Waits for the service worker to take this page's requests. */
async function control() {
  await navigator.serviceWorker.register(`${base}demo-sw.js`, { scope: base });
  if (navigator.serviceWorker.controller) return;
  const taken = new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
  await navigator.serviceWorker.ready;
  // A page reloaded past its cache is never taken: reloaded once more, it is.
  await Promise.race([taken, new Promise((resolve) => setTimeout(resolve, 1000))]);
  if (!navigator.serviceWorker.controller) {
    location.reload();
    await new Promise(() => {});
  }
}

/** A request for a file to download, or to open in a tab, goes past the service worker: the page asks for it, then gives it. */
async function give(e: MouseEvent) {
  const link = (e.target as Element).closest?.<HTMLAnchorElement>('a[download][href^="/api/"], a[target="_blank"][href^="/api/"]');
  if (!link) return;
  e.preventDefault();
  const tab = link.hasAttribute("download") ? null : window.open(""); // now: later isn't the click any more
  const res = await fetch(link.href);
  if (!res.ok) return tab?.close();
  const file = document.createElement("a");
  file.href = URL.createObjectURL(await res.blob());
  if (tab) {
    tab.location.replace(file.href); // kept as long as this page: the tab may be reloaded
    return;
  }
  file.download = link.download || (res.headers.get("Content-Disposition")?.match(/filename="?([^";]+)/)?.[1] ?? link.href.split("/").pop()!);
  file.click();
  setTimeout(() => URL.revokeObjectURL(file.href), 60_000);
}

async function start() {
  if (!("serviceWorker" in navigator)) throw new Error(i18n.t("demo.unsupported"));
  const server = new Worker(new URL("./server.ts", import.meta.url), { type: "module" });
  const ready = new Promise<void>((resolve, reject) => {
    server.onmessage = ({ data }: MessageEvent<number | string>) => {
      if (typeof data === "number") bar.value = data * 0.85; // the rest is for starting it and its data
      else if (data === "ready") resolve();
      else reject(new Error(data));
    };
    server.onerror = (e) => reject(new Error(e.message));
  });
  readFor(server);
  await ready;
  // Only now: a page left while it registers its service worker can leave WebKit installing it until the browser is quit.
  await Promise.race([control(), new Promise((_, reject) => setTimeout(() => reject(new Error(i18n.t("demo.stuck"))), 10_000))]);
  navigator.serviceWorker.addEventListener("message", (e: MessageEvent<Ask>) => server.postMessage(e.data, [e.ports[0], e.data.body]));
  navigator.serviceWorker.startMessages();
  // No passkeys: one would stay on the visitor's device once its account is gone.
  Reflect.deleteProperty(window, "PublicKeyCredential");
  for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
  // Another visit's: its documents are gone.
  if (location.pathname.startsWith(`${base}documents/`)) history.replaceState(null, "", base);
  document.addEventListener("click", (e) => void give(e), true);
  localStorage.setItem("kipitidy.install-dismissed", "1"); // the demo isn't to install
  bar.value = 0.92;
  await seed();
}

// The website's page says its language.
const lang = new URLSearchParams(location.search).get("lang");
if (isLanguage(lang)) {
  setLanguage(lang);
  history.replaceState(null, "", location.pathname);
}

// start.html's, which the app takes the place of.
const status = document.querySelector<HTMLElement>(".start p")!;
const bar = document.querySelector<HTMLProgressElement>(".start progress")!;
status.textContent = i18n.t("demo.starting");
bar.setAttribute("aria-label", i18n.t("demo.starting"));
try {
  await start();
  bar.value = 1;
  await import("../main");
} catch (err) {
  console.error(err);
  bar.remove();
  status.textContent = i18n.t("demo.failed", { error: err instanceof Error ? err.message : String(err) });
}
