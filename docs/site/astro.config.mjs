import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";

export default defineConfig({
  integrations: [
    starlight({
      title: "Cairn",
      social: [],
      sidebar: [
        { label: "Start", items: ["why", "install", "quickstart", "console"] },
        { label: "Guides", items: ["guides/runbooks", "guides/ci-gate", "guides/mcp", "guides/eval-cookbook", "action"] },
        { label: "Reference", items: [{ autogenerate: { directory: "." } }] },
      ],
    }),
  ],
});
