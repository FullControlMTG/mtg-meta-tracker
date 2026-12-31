import "./globals.css";
import type { Metadata, Viewport } from "next";
import type { ReactNode } from "react";
import { Footer } from "@/components/Footer";
import { Nav } from "@/components/Nav";
import { SessionProvider } from "@/components/SessionProvider";
import { BRAND_THEME_COLOR, SITE_DESCRIPTION, SITE_NAME, SITE_URL } from "@/lib/site";

// metadataBase makes the file-convention og:image and twitter:image URLs absolute,
// which crawlers require. A page that sets its own openGraph or twitter object
// replaces these wholesale, so it must repeat the site-wide fields.
export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: SITE_NAME,
  description: SITE_DESCRIPTION,
  openGraph: { siteName: SITE_NAME, type: "website", locale: "en_US" },
  twitter: { card: "summary_large_image" },
};

export const viewport: Viewport = { themeColor: BRAND_THEME_COLOR };

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <SessionProvider>
          <Nav />
          {children}
          <Footer />
        </SessionProvider>
      </body>
    </html>
  );
}
