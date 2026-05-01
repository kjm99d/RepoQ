import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";

// Set VITE_API_BASE=http://prod-api.example.com to point dev/build to a different backend.
// When unset, the dev proxy falls back to http://localhost:8080.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const apiBase = env.VITE_API_BASE || "http://localhost:8080";
  const appVersion = env.VITE_APP_VERSION || process.env.VITE_APP_VERSION || "dev";

  return {
    plugins: [react()],
    define: {
      __VERSION__: JSON.stringify(appVersion),
    },
    server: {
      port: 5173,
      proxy: {
        "/api": apiBase,
        "/admin/api": apiBase,
        "/ask": apiBase,
        "/login": apiBase,
        "/logout": apiBase,
        "/health": apiBase,
      },
    },
    build: {
      sourcemap: true,
      target: "es2022",
      chunkSizeWarningLimit: 1000,
    },
  };
});
