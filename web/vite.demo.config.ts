import { demo } from "@kipit-labs/kipitidy/demo-vite";
import { mergeConfig } from "vite";

import app from "./vite.config";

export default mergeConfig(app, {
  plugins: [demo({ id: "kipitfit", icon: "/icon.svg", light: { ink: "#2a1a2e", bar: "#0d7d6c" }, dark: { ink: "#fafafa", bar: "#3dd6b0" } })],
});
