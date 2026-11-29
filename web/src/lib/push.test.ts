import i18n from "i18next";
import { afterEach, beforeAll, describe, expect, it } from "vitest";

import en from "@/locales/en.json";
import fr from "@/locales/fr.json";
import { deviceLabel, deviceName } from "./push";

describe("deviceName", () => {
  it.each([
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1", "Safari on iOS"],
    ["Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 CriOS/131.0 Mobile/15E148 Safari/604.1", "Chrome on iOS"],
    ["Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36", "Chrome on Android"],
    ["Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/131.0 Safari/537.36 Edg/131.0", "Edge on Windows"],
    ["Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox on Linux"],
    ["curl/8", "Browser"],
  ])("%s", (ua, want) => expect(deviceName(ua)).toBe(want));
});

describe("deviceLabel", () => {
  beforeAll(() => i18n.init({ lng: "en", resources: { en: { translation: en }, fr: { translation: fr } } }));
  afterEach(() => i18n.changeLanguage("en"));
  it("names the device in the UI language, an unknown one too", async () => {
    const android = "Mozilla/5.0 (Linux; Android 14) AppleWebKit/537.36 Chrome/131.0 Mobile Safari/537.36";
    expect(deviceLabel(i18n.t, android)).toBe("Chrome on Android");
    expect(deviceLabel(i18n.t, "")).toBe("Unknown browser");
    await i18n.changeLanguage("fr");
    expect(deviceLabel(i18n.t, android)).toBe("Chrome sur Android");
    expect(deviceLabel(i18n.t, "curl/8")).toBe("Navigateur");
  });
});
