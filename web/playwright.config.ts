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
  // "github" shows failed tests in the pull request, also those that passed at the second attempt
  reporter: process.env.CI ? [["list"], ["github"], ["html", { open: "never" }]] : "list",
  // Requests of a page with a service worker cannot always be replaced by a test
  use: {
    baseURL,
    locale: "en-US",
    // The records of passed tests stay on the disk until the worker ends, and a runner of CI has little space
    trace: process.env.CI ? "on-first-retry" : "retain-on-failure",
    serviceWorkers: "block",
  },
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
