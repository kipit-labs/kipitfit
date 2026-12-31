// The website's demo: the app and its server, both in this tab (@kipit-labs/kipitidy/demo-page). Reloading starts it over.
import { accountsNamespace } from "@kipit-labs/accounts";
import { giveFiles, startDemo, takeLanguage } from "@kipit-labs/kipitidy/demo-page";

import i18n, { isLanguage, languages, setLanguage } from "@/i18n";

import { seed } from "./seed";

/** What can't work in a browser says so, where it is shown. */
function sayLimits() {
  for (const lng of languages) {
    const t = i18n.getFixedT(lng);
    i18n.addResourceBundle(lng, "translation", { push: { unsupported: t("demo.push"), needsInstall: t("demo.push") }, friends: { addDescription: t("demo.link") } }, true, true);
    i18n.addResourceBundle(lng, accountsNamespace, { agents: { none: t("demo.agents") }, passkeys: { unavailable: t("demo.noPasskey") } }, true, true);
  }
}

const lang = takeLanguage();
if (isLanguage(lang)) setLanguage(lang);

sayLimits();
await startDemo({
  worker: () => new Worker(new URL("./server.ts", import.meta.url), { type: "module" }),
  base: import.meta.env.BASE_URL,
  texts: {
    starting: i18n.t("demo.starting"),
    unsupported: i18n.t("demo.unsupported"),
    stuck: i18n.t("demo.stuck"),
    failed: (error) => i18n.t("demo.failed", { error }),
  },
  prepare: async (_server, progress) => {
    // Another visit's: its account is gone.
    for (const key of ["kipitfit.live", "kipitfit.outbox"]) localStorage.removeItem(key);
    giveFiles();
    progress(0.5);
    await seed();
  },
  open: () => import("../main"),
});
