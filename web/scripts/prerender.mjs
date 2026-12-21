// Renders the home page after both Vite builds, once per language and per registration setting: dist/home.en.html and
// home.fr.html where sign-up is closed, home.en.open.html and home.fr.open.html where anyone may sign up. The server
// picks one (internal/delivery/http/home.go).
import { readFile, rm, writeFile } from "node:fs/promises";

const { render, languages } = await import("../dist-ssr/entry-server.js");
const file = new URL("../dist/home.html", import.meta.url);
const template = await readFile(file, "utf8");
if (!template.includes("<!--home-->")) throw new Error("dist/home.html has no <!--home--> placeholder");

const metaIn = async (lang) => JSON.parse(await readFile(new URL(`../src/locales/${lang}.json`, import.meta.url), "utf8")).home.meta;
const english = await metaIn("en");

for (const lang of languages) {
  const meta = await metaIn(lang);
  let html = template.replace('<html lang="en">', `<html lang="${lang}">`);
  // The template's head is written in English; swap in this language's text.
  for (const key of Object.keys(english)) {
    if (!html.includes(english[key])) throw new Error(`home.html does not contain home.meta.${key} from en.json`);
    html = html.replaceAll(english[key], meta[key]);
  }
  for (const open of [false, true]) {
    const body = await render(lang, open);
    const page = html.replace("<!--home-->", () => body);
    await writeFile(new URL(`../dist/home.${lang}${open ? ".open" : ""}.html`, import.meta.url), page);
  }
}
await rm(file);
await rm(new URL("../dist-ssr", import.meta.url), { recursive: true });
