// Hono application setup
//
// One Cloud Run service serves two landing pages via host-based routing:
// the apex (keyforge.cards) plus the amasser subdomain. Each site
// has its own folder under src/public.
import { Hono } from "hono";
import { serveStatic } from "hono/deno";

export const app = new Hono();

// Health check endpoint
app.get("/health", (c) => c.text("OK"));

// Shared favicon across all sites
app.get("/favicon.svg", serveStatic({ path: "./src/public/favicon.svg" }));

// Shared crawler policy across all sites: search engines yes, AI crawlers no
app.get("/robots.txt", serveStatic({ path: "./src/public/robots.txt" }));

// Shared themes across all sites. theme/themes.json is the source; run
// `deno task theme` to write theme.css and theme.js.
app.get("/theme/*", serveStatic({ root: "./src/public" }));

// Resolve which site to serve from the request host. Deno.serve builds the
// request URL from the Host header, so the subdomain is available here.
function siteFromUrl(url: string): "amasser" | "keyforge" {
  const subdomain = new URL(url).hostname.split(".")[0];
  if (subdomain === "amasser") return "amasser";
  return "keyforge";
}

// Static assets for the resolved site. serveStatic answers "/" with the
// site's index.html.
app.use(
  "/*",
  (c, next) =>
    serveStatic({ root: `./src/public/${siteFromUrl(c.req.url)}` })(c, next),
);
