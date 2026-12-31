import type { Config } from "prettier";
import type { PluginOptions } from "prettier-plugin-tailwindcss";

const config: Config & PluginOptions = {
  tailwindStylesheet: "./src/index.css",
  plugins: ["prettier-plugin-tailwindcss"],
};

export default config;
