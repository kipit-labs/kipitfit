import { renderToStaticMarkup } from "react-dom/server";

import i18n, { languages, type Language } from "@/i18n";

import { HomePage } from "./HomePage";

export { languages };

/** The home page's markup in lang, for a server where anyone may sign up (open) or not. */
export async function render(lang: Language, open: boolean): Promise<string> {
  await i18n.changeLanguage(lang);
  return renderToStaticMarkup(<HomePage open={open} />);
}
