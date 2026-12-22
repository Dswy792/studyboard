import { cpSync } from "node:fs";
import { defineConfig } from "vite";

export default defineConfig({
  build: { outDir: '../assets/web/dist', emptyOutDir: true },
  plugins: [
    {
      name: "local-pdf-resources",
      apply: "build",
      writeBundle({ dir }) {
        for (const folder of ["cmaps", "standard_fonts", "wasm", "iccs"]) {
          cpSync("node_modules/pdfjs-dist/" + folder, dir + "/" + folder, {
            recursive: true,
          });
        }
      },
    },
  ],
});
