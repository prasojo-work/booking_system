import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // Standalone output is only needed for the production Docker image. Keeping it
  // off for local builds lets `next start` run normally (Next warns that
  // standalone output must be served via node .next/standalone/server.js).
  output: process.env.NEXT_STANDALONE === "1" ? "standalone" : undefined,
  reactStrictMode: true,
  poweredByHeader: false,
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "X-Frame-Options", value: "SAMEORIGIN" },
        ],
      },
    ];
  },
};

export default nextConfig;
