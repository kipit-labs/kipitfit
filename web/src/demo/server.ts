// The demo's server: kipitfit's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "@kipit-labs/kipitidy/demo-files";
import { answerPage, compile, startServer } from "@kipit-labs/kipitidy/demo-worker";

import program from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";

const env = {
  KIPITFIT_APP_URL: location.origin,
  KIPITFIT_DATA_DIR: "/data",
  KIPITFIT_SETUP_TOKEN: "demo",
  KIPITFIT_SECRET_KEY: crypto.randomUUID(), // authenticator apps
  KIPITFIT_ADMIN_MFA: "false", // the admin pages without a second factor to set up
};
answerPage(startServer({ program: compile(program), runtime, env, files: memoryFiles() }).then(([handle]) => handle));
