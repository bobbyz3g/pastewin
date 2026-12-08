import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";

// Inline production CSS and JS into index.html so WebView2 loads the app in a
// single resource request instead of multiple IPC roundtrips on startup.
function inlineProductionAssets(): Plugin {
  return {
    name: "inline-production-assets",
    apply: "build",
    enforce: "post",
    generateBundle(_, bundle) {
      const htmlAsset = bundle["index.html"];
      if (!htmlAsset || htmlAsset.type !== "asset") return;
      let html = String(htmlAsset.source);
      const removed: string[] = [];
      for (const [fileName, output] of Object.entries(bundle)) {
        if (output.type === "asset" && fileName.endsWith(".css")) {
          const cssTag = new RegExp(
            `<link\\s+[^>]*href=["']\\/?${fileName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}["'][^>]*>`,
          );
          if (cssTag.test(html)) {
            html = html.replace(
              cssTag,
              () => `<style>${String(output.source)}</style>`,
            );
            removed.push(fileName);
          }
        } else if (output.type === "chunk" && output.isEntry) {
          const jsTag = new RegExp(
            `<script\\s+[^>]*src=["']\\/?${fileName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}["'][^>]*></script>`,
          );
          if (jsTag.test(html)) {
            const safeCode = output.code.replace(/<\/script/gi, "<\\/script");
            html = html.replace(jsTag, "");
            html = html.replace(
              "</body>",
              () => `<script>${safeCode}</script></body>`,
            );
            removed.push(fileName);
          }
        }
      }
      for (const fileName of removed) {
        delete bundle[fileName];
      }
      htmlAsset.source = html;
    },
  };
}

// https://vitejs.dev/config/
export default defineConfig({
  publicDir: false,
  build: {
    rollupOptions: {
      output: {
        format: "iife",
        codeSplitting: false,
      },
    },
  },
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  plugins: [react(), wails("./bindings"), inlineProductionAssets()],
});
