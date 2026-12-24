import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// Dev: Vite proxies HTTP and WebSocket to the Go server (default :8080).
const backend = "http://127.0.0.1:8080";
const backendWs = "ws://127.0.0.1:8080";

export default defineConfig({
  resolve: {
    alias: {
      "@wsproto": fileURLToPath(new URL("./src/wsproto/index.ts", import.meta.url)),
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    sourcemap: true,
  },
  server: {
    port: 5173,
    proxy: {
      "/api": { target: backend, changeOrigin: true },
      "/ws": { target: backendWs, ws: true },
      "/health": { target: backend, changeOrigin: true },
      "/swagger": { target: backend, changeOrigin: true },
    },
  },
});
