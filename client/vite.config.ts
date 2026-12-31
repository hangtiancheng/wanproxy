import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  define: {
    "import.meta.env.VITE_SERVER_PORT": JSON.stringify(
      process.env.SERVER_PORT || "3101",
    ),
    "import.meta.env.VITE_MONITOR_PORT": JSON.stringify(
      process.env.MONITOR_PORT || "9901",
    ),
    "import.meta.env.VITE_SSH_ECHO_PORT": JSON.stringify(
      process.env.SSH_ECHO_PORT || "8349",
    ),
  },
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": path.resolve(import.meta.dirname, "./src"),
    },
  },
  server: {
    port: Number(process.env.CLIENT_PORT || 5173),
    strictPort: true,
  },
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: "react-vendor",
              test: /node_modules[\\/](react|react-dom|scheduler|react-router|react-router-dom)[\\/]/,
            },
            {
              name: "ui-vendor",
              test: /node_modules[\\/](@base-ui|@floating-ui|lucide-react)[\\/]/,
            },
          ],
        },
      },
    },
  },
});
