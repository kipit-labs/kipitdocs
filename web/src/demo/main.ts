// The website's demo: the app and its server, both in this tab (@kipit-labs/kipitidy/demo-page). Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";
import { giveFiles, startDemo, takeLanguage } from "@kipit-labs/kipitidy/demo-page";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import { readFor } from "./reader";
import { seed } from "./seed";

const base = import.meta.env.BASE_URL;

const lang = takeLanguage();
if (isLanguage(lang)) setLanguage(lang);

await startDemo({
  worker: () => {
    const server = new Worker(new URL("./server.ts", import.meta.url), { type: "module" });
    readFor(server);
    return server;
  },
  base,
  texts: {
    starting: i18n.t("demo.starting"),
    unsupported: i18n.t("demo.unsupported"),
    stuck: i18n.t("demo.stuck"),
    failed: (error) => i18n.t("demo.failed", { error }),
  },
  prepare: async (_server, progress) => {
    for (const l of languages) i18n.addResourceBundle(l, accountsNamespace, { passkeys: { unavailable: i18n.getResource(l, "translation", "demo.noPasskey") } }, true, true);
    // Another visit's: its documents are gone.
    if (location.pathname.startsWith(`${base}documents/`)) history.replaceState(null, "", base);
    giveFiles();
    progress(0.5);
    await seed();
  },
  open: () => import("../main"),
});
