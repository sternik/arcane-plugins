import adapter from "@sveltejs/adapter-static";
import { sveltekit } from "@sveltejs/kit/vite";
import tailwindcss from "@tailwindcss/vite";
import Icons from "unplugin-icons/vite";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [
    tailwindcss(),
    sveltekit({
      adapter: adapter({ pages: "dist" }),
      embedded: true,
      version: { pollInterval: 0 },
      output: { bundleStrategy: "inline" },
      paths: { relative: false },
    }),
    Icons({
      compiler: "svelte",
      iconCustomizer: (_collection, _icon, props) => {
        props["aria-hidden"] = "true";
      },
    }),
  ],
});
