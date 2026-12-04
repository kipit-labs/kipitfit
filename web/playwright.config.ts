import { defineConfig, devices } from "@playwright/test";

// E2E_PORT moves the servers when 8092 is taken (another checkout running its tests); the mail and sign-in ones follow.
const port = Number(process.env.E2E_PORT ?? 8092);
const smtpPort = port - 5500;
export const OIDC_PORT = port - 5400;
export const SETUP_TOKEN = "e2e-setup-token";
// A second app, connected to a fake kipitid that serves its sync too (e2e/kipitid.e2e.ts).
const connectedPort = port + 300;
export const CONNECTED_APP = `http://localhost:${connectedPort}`;
export const KIPITID_PORT = port - 5300;

// UI tests drive the real app (Go binary, embedded build, SQLite) in a real browser: WebKit at phone size, as on the
// iPhone, and Chromium at desktop size. Run them with `make e2e`, which builds bin/kipitfit first. Each run starts the
// server on a fresh database, which is the cleanup: kipitfit has no account deletion.
export default defineConfig({
  testDir: "e2e",
  testMatch: "*.e2e.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0, // a flaky test is a bug to fix, not to retry
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  globalSetup: "./e2e/global-setup.ts",
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "iphone", use: { ...devices["iPhone 13"] } },
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
  ],
  webServer: [
    // A fake SMTP server: the emails the app sends land in e2e-mail/, for the tests to read (e2e/mail.ts).
    { command: `exec node e2e/smtp.mjs ${smtpPort}`, port: smtpPort, reuseExistingServer: false },
    // A fake kipitid (e2e/oidc.mjs) to sign in at, next to passwords.
    { command: `exec node e2e/oidc.mjs ${OIDC_PORT} http://localhost:${port}`, port: OIDC_PORT, reuseExistingServer: false },
    // The connected app's fake kipitid, with the sync.
    { command: `exec node e2e/oidc.mjs ${KIPITID_PORT} ${CONNECTED_APP} kipitid`, port: KIPITID_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-data-kipitid && exec ../bin/kipitfit",
      url: `${CONNECTED_APP}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITFIT_ADDR: `:${connectedPort}`,
        KIPITFIT_DATA_DIR: "e2e-data-kipitid",
        // As in a world: kipitid is the only way in.
        KIPITFIT_LOCAL_LOGIN: "false",
        KIPITFIT_APP_URL: CONNECTED_APP,
        KIPITFIT_S3_ENDPOINT: "",
        KIPITFIT_OIDC_ISSUER: `http://localhost:${KIPITID_PORT}`,
        KIPITFIT_OIDC_CLIENT_ID: "kipitfit",
        KIPITFIT_OIDC_CLIENT_SECRET: "e2e-oidc-secret-0123456789abcdef",
        // Turns on authenticator apps (TOTP), which admins need for the admin pages.
        KIPITFIT_SECRET_KEY: "e2e-secret-key-0123456789abcdef0123456789",
        KIPITFIT_REAL_IP_HEADER: "X-Real-IP",
        KIPITFIT_TRUSTED_PROXIES: "127.0.0.1,::1",
      },
    },
    {
    command: "rm -rf e2e-data && exec ../bin/kipitfit",
    url: `http://localhost:${port}/api/health`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      KIPITFIT_ADDR: `:${port}`,
      KIPITFIT_DATA_DIR: "e2e-data",
      KIPITFIT_APP_URL: `http://localhost:${port}`,
      KIPITFIT_SETUP_TOKEN: SETUP_TOKEN,
      // On, so the sign-up page can be tested; invites work either way (the API tests cover it off).
      KIPITFIT_REGISTRATION_ENABLED: "true",
      KIPITFIT_S3_ENDPOINT: "",
      KIPITFIT_SMTP_HOST: "127.0.0.1",
      KIPITFIT_SMTP_PORT: String(smtpPort),
      KIPITFIT_SMTP_SECURITY: "none",
      KIPITFIT_SMTP_FROM: "kipitfit <fit@e2e.test>",
      KIPITFIT_OIDC_ISSUER: `http://localhost:${OIDC_PORT}`,
      KIPITFIT_OIDC_CLIENT_ID: "kipitfit",
      KIPITFIT_OIDC_CLIENT_SECRET: "e2e-oidc-secret-0123456789abcdef",
      // Each test's browsers send an address of their own (e2e/fixtures.ts).
      // Turns on authenticator apps (TOTP), which admins need for the admin pages.
      KIPITFIT_SECRET_KEY: "e2e-secret-key-0123456789abcdef0123456789",
      KIPITFIT_REAL_IP_HEADER: "X-Real-IP",
      KIPITFIT_TRUSTED_PROXIES: "127.0.0.1,::1",
    },
  },
  ],
});
