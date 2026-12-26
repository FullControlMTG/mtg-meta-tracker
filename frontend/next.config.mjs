/** @type {import('next').NextConfig} */
const backend = process.env.BACKEND_ORIGIN ?? "http://localhost:8080";

const nextConfig = {
  output: "standalone",
  // Proxy API calls to the Go backend so the session cookie stays same-site.
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${backend}/api/:path*` }];
  },
  // Deck pages moved to /decks/<uuid>; keep old links working. Note this only
  // affects page routes — the backend API is still /api/decklists/*, and the
  // rewrite above matches first.
  async redirects() {
    return [
      { source: "/decklists", destination: "/decks", permanent: true },
      { source: "/decklists/:path*", destination: "/decks/:path*", permanent: true },
      // A deck isn't a cube's, so its page left the cube. Matched here rather than by
      // the cube route because the cube layout 404s a viewer who can't read the cube
      // in the URL, and a deck they can read may still carry that cube's tag. `new`
      // is the cube's upload form, not a deck id.
      {
        source: "/cube/:cubeId/decks/:deckId((?!new$)[^/]+)",
        destination: "/decks/:deckId",
        permanent: true,
      },
      // Profiles moved to the top level (/<username>, D5). The query string rides
      // along, so a "/users/x?cube=…" link still opens that cube's stats. Next
      // answers `permanent` with a 308; statusCode pins the 301 the contract names.
      { source: "/users/:username", destination: "/:username", statusCode: 301 },
      { source: "/users/:username/:path*", destination: "/:username/:path*", statusCode: 301 },
    ];
  },
  images: {
    remotePatterns: [{ protocol: "https", hostname: "cards.scryfall.io" }],
  },
};

export default nextConfig;
