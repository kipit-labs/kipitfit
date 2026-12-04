import { writeFile } from "node:fs/promises";
import { request, type APIResponse, type FullConfig } from "@playwright/test";

import { SETUP_TOKEN } from "../playwright.config";
import { ADMIN, ADMIN_STATE, PASSWORD } from "./fixtures";
import { totp } from "./totp";

const ok = async (step: string, res: APIResponse) => {
  if (!res.ok()) throw new Error(`${step}: ${res.status()} ${await res.text()}`);
  return res;
};

// Creates the admin on the run's fresh database, with the authenticator app admin pages need, and keeps its session
// (passed its second factor) for the tests' invites (fixtures.ts adminAPI).
export default async function globalSetup(config: FullConfig) {
  const api = await request.newContext({ baseURL: config.projects[0].use.baseURL });
  await ok("setup", await api.post("/api/auth/setup", { data: { setupToken: SETUP_TOKEN, email: ADMIN, name: "Admin", password: PASSWORD } }));
  const { secret } = await (await ok("totp", await api.post("/api/me/totp", { data: { password: PASSWORD } }))).json();
  await ok("totp on", await api.put("/api/me/totp", { data: { code: totp(secret) } }));
  await api.storageState({ path: ADMIN_STATE });
  await writeFile(`${ADMIN_STATE}.secret`, secret);
  await api.dispose();
}
