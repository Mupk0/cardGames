import { defineConfig } from "@playwright/test";
import { MAIL_PORT } from "./e2e/mailbox";

// The tests need a database with migrations (DATABASE_URL) and a built client: see `make test-e2e`.
const port = 18080;
const baseURL = `http://127.0.0.1:${port}`;

export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  workers: 1, // players of parallel tests would be matched with each other
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  // Requests of a page with a service worker cannot always be replaced by a test
  use: { baseURL, locale: "en-US", trace: "retain-on-failure", serviceWorkers: "block" },
  // WebKit is the engine of Safari, and of every browser on an iPhone
  projects: [
    { name: "chromium", use: { browserName: "chromium" } },
    { name: "webkit", use: { browserName: "webkit" } },
  ],
  webServer: {
    command: "go run ./cmd/server",
    cwd: "..",
    url: `${baseURL}/health`,
    timeout: 120_000,
    env: {
      HTTP_ADDR: `127.0.0.1:${port}`,
      ALLOWED_ORIGINS: baseURL,
      SMTP_ADDR: `127.0.0.1:${MAIL_PORT}`,
      MAIL_FROM: "game@example.com",
      BOT_OFFER_DELAY: "5",
      TRUST_PROXY: "1", // every player has their own address, see e2e/players.ts
    },
  },
});
