import type { Config } from "tailwindcss";

// en-micro lens palette: "ink" neutrals, a cyan "beam" accent, amber for
// values and violet for logic in the query syntax.
export default {
  darkMode: "class",
  content: ["./app/**/*.{ts,tsx}", "./components/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        ink: {
          50: "#f6f7f9", 100: "#eceef2", 200: "#d5d9e1", 300: "#b0b8c6", 400: "#8792a6",
          500: "#68758b", 600: "#535e72", 700: "#444d5d", 800: "#2a303b", 900: "#161a21", 950: "#0b0d12",
        },
        beam: { 300: "#67e8f9", 400: "#22d3ee", 500: "#06b6d4", 600: "#0891b2", 700: "#0e7490" },
      },
      fontFamily: {
        sans: ["ui-sans-serif", "system-ui", "-apple-system", "Segoe UI", "Roboto", "sans-serif"],
        mono: ["ui-monospace", "SFMono-Regular", "JetBrains Mono", "Menlo", "monospace"],
      },
    },
  },
  plugins: [],
} satisfies Config;
