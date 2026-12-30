import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";

// Dev: Vite proxies HTTP and WebSocket to the Go server (default :8080).
const backend = "http://127.0.0.1:8080";
const backendWs = "ws://127.0.0.1:8080";

export default defineConfig({
  // Relative addresses: the same build works at the root of a site and under a path, such as /games/
  base: "./",
  resolve: {
    alias: {
      "@wsproto": fileURLToPath(new URL("./src/wsproto/index.ts", import.meta.url)),
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    // The server publishes everything in dist: a map would show the sources. To read the stack of a client
    // error, build the same commit with `npx vite build --sourcemap --outDir <a folder outside dist>`.
    sourcemap: false,
    // Older than the default of Vite: players have old phones too.
    target: ["es2020", "edge88", "firefox78", "chrome87", "safari14"],
    // Messages for developers do not get into the build. Warnings and errors do.
    rolldownOptions: { treeshake: { manualPureFunctions: ["console.log", "console.debug"] } },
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
