import { createHash, generateKeyPairSync, randomBytes, sign, type KeyObject } from "node:crypto";
import type { BrowserContext } from "@playwright/test";

// A software authenticator for the browser in a test: navigator.credentials goes to the test process, which holds the
// passkey and answers as a phone would (user verified, "none" attestation). Real browsers in headless tests have none.

const b64 = (b: Uint8Array) => Buffer.from(b).toString("base64url");

/** Minimal CBOR: unsigned and negative integers, byte and text strings, maps. */
function cbor(v: unknown): Buffer {
  const head = (major: number, n: number) =>
    n < 24 ? Buffer.from([(major << 5) | n]) : n < 256 ? Buffer.from([(major << 5) | 24, n]) : Buffer.from([(major << 5) | 25, n >> 8, n & 255]);
  if (typeof v === "number") return v >= 0 ? head(0, v) : head(1, -1 - v);
  if (typeof v === "string") return Buffer.concat([head(3, Buffer.byteLength(v)), Buffer.from(v)]);
  if (v instanceof Uint8Array) return Buffer.concat([head(2, v.length), v]);
  const entries = v instanceof Map ? [...v] : Object.entries(v as object);
  return Buffer.concat([head(5, entries.length), ...entries.flatMap(([k, x]) => [cbor(k), cbor(x)])]);
}

type Options = { challenge: string; rpId: string; userId?: string };

class Authenticator {
  private key?: KeyObject;
  private id = randomBytes(16);
  private user = Buffer.alloc(0);
  private count = 0;

  constructor(private origin: string) {}

  private authData(rpId: string, flags: number) {
    const count = Buffer.alloc(4);
    count.writeUInt32BE(this.count);
    return Buffer.concat([createHash("sha256").update(rpId).digest(), Buffer.from([flags]), count]);
  }

  private clientData(type: string, challenge: string) {
    return Buffer.from(JSON.stringify({ type, challenge, origin: this.origin, crossOrigin: false }));
  }

  create(o: Options) {
    const { privateKey, publicKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    this.key = privateKey;
    this.user = Buffer.from(o.userId ?? "", "base64url");
    const jwk = publicKey.export({ format: "jwk" });
    const cose = cbor(new Map<number, unknown>([[1, 2], [3, -7], [-1, 1], [-2, Buffer.from(jwk.x!, "base64url")], [-3, Buffer.from(jwk.y!, "base64url")]]));
    const idLen = Buffer.from([this.id.length >> 8, this.id.length & 255]);
    const data = Buffer.concat([this.authData(o.rpId, 0x45), Buffer.alloc(16), idLen, this.id, cose]); // UP | UV | AT
    return {
      id: b64(this.id),
      clientDataJSON: b64(this.clientData("webauthn.create", o.challenge)),
      attestationObject: b64(cbor({ fmt: "none", attStmt: {}, authData: data })),
    };
  }

  get(o: Options) {
    if (!this.key) throw new Error("no passkey on this authenticator");
    this.count++;
    const data = this.authData(o.rpId, 0x05); // UP | UV
    const client = this.clientData("webauthn.get", o.challenge);
    const signature = sign("sha256", Buffer.concat([data, createHash("sha256").update(client).digest()]), { key: this.key, dsaEncoding: "der" });
    return { id: b64(this.id), clientDataJSON: b64(client), authenticatorData: b64(data), signature: b64(signature), userHandle: b64(this.user) };
  }
}

/** Gives the pages of context a passkey authenticator, shared by all its pages and kept across reloads. */
export async function withAuthenticator(context: BrowserContext, origin: string) {
  const a = new Authenticator(origin);
  await context.exposeBinding("__passkey", (_, op: "create" | "get", o: Options) => (op === "create" ? a.create(o) : a.get(o)));
  await context.addInitScript(() => {
    const call = (window as unknown as { __passkey: (op: string, o: unknown) => Promise<Record<string, string>> }).__passkey;
    const enc = (b: BufferSource) => {
      const u = b instanceof ArrayBuffer ? new Uint8Array(b) : new Uint8Array(b.buffer, b.byteOffset, b.byteLength);
      return btoa(String.fromCharCode(...u)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
    };
    const dec = (s: string) => Uint8Array.from(atob(s.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0)).buffer;
    const credential = (r: Record<string, string>, response: object) => ({
      id: r.id,
      rawId: dec(r.id),
      type: "public-key",
      authenticatorAttachment: "platform",
      getClientExtensionResults: () => ({}),
      response,
    });
    window.PublicKeyCredential ??= function PublicKeyCredential() {} as unknown as typeof PublicKeyCredential;
    Object.defineProperty(navigator, "credentials", {
      value: {
        async create({ publicKey: p }: CredentialCreationOptions) {
          const r = await call("create", { challenge: enc(p!.challenge), rpId: p!.rp.id ?? location.hostname, userId: enc(p!.user.id) });
          const response = { clientDataJSON: dec(r.clientDataJSON), attestationObject: dec(r.attestationObject), getTransports: () => ["internal"] };
          return credential(r, response);
        },
        async get({ publicKey: p }: CredentialRequestOptions) {
          const r = await call("get", { challenge: enc(p!.challenge), rpId: p!.rpId ?? location.hostname });
          const response = {
            clientDataJSON: dec(r.clientDataJSON),
            authenticatorData: dec(r.authenticatorData),
            signature: dec(r.signature),
            userHandle: dec(r.userHandle),
          };
          return credential(r, response);
        },
      },
    });
  });
}
