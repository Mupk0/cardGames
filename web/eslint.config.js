import eslint from "@eslint/js";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  eslint.configs.recommended,
  ...tseslint.configs.recommended,
  { ignores: ["dist/**", "node_modules/**", "playwright-report/**", "test-results/**"] },
  {
    files: ["**/*.ts"],
    languageOptions: {
      ecmaVersion: 2022,
      sourceType: "module",
      globals: { ...globals.browser },
    },
  },
  {
    // The rest of the client uses a game only through GameModule; the state holds the parts of all games
    files: ["src/**/*.ts"],
    ignores: ["src/js/games/**", "src/js/state.ts", "**/*.test.ts"],
    rules: { "no-restricted-imports": ["error", { patterns: ["**/games/*"] }] },
  },
  {
    files: ["public/*.js"],
    languageOptions: { sourceType: "script", globals: { ...globals.browser, ...globals.serviceworker } },
  },
  {
    files: ["scripts/**/*.mjs"],
    // The functions given to the page run in the browser
    languageOptions: { globals: { ...globals.node, ...globals.browser } },
  }
);
