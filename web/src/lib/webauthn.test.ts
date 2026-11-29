import { describe, expect, it } from "vitest";

import { fromB64, toB64 } from "./webauthn";

describe("base64url", () => {
  it("round-trips bytes of every length, unpadded", () => {
    for (const n of [0, 1, 2, 3, 31, 32, 65]) {
      const bytes = Uint8Array.from({ length: n }, (_, i) => (i * 37 + 250) % 256);
      const s = toB64(bytes.buffer) ?? "";
      expect(s).not.toMatch(/[+/=]/);
      expect(Array.from(fromB64(s))).toEqual(Array.from(bytes));
    }
  });
  it("leaves a missing buffer missing", () => expect(toB64(null)).toBeUndefined());
});
