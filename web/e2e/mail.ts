import { readFile } from "node:fs/promises";
import { expect } from "@playwright/test";

/** The text of the latest email to address, once it arrived (quoted-printable decoded). */
export async function mailTo(address: string): Promise<string> {
  let text = "";
  await expect
    .poll(async () => {
      text = await readFile(`e2e-mail/${address}.eml`, "utf8").catch(() => "");
      return text;
    }, `an email to ${address}`)
    .not.toBe("");
  const body = text.slice(text.indexOf("\n\n") + 2);
  return Buffer.from(body.replace(/=\n/g, "").replace(/=([0-9A-F]{2})/g, (_, h) => String.fromCharCode(parseInt(h, 16))), "latin1").toString("utf8");
}

/** The first link to the app in an email. */
export const linkIn = (text: string) => new URL(/http:\/\/localhost:\d+\/\S+/.exec(text)![0]);
