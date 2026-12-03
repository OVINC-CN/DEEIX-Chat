import type { Metadata, Viewport } from "next";
import { JetBrains_Mono } from "next/font/google";

import { AppVersionGuard } from "@/features/shell";
import { AppI18nProvider } from "@/i18n/app-i18n-provider";
import { CapabilitiesProvider } from "@/shared/capabilities";
import { BrandingProvider } from "@/shared/config/branding-provider";
import { DevtoolsBrandBanner } from "@/shared/components/devtools-brand-banner";
import { ThemeBootstrapScript } from "@/shared/components/theme-bootstrap-script";
import { ThemeProvider } from "@/shared/components/theme-provider";
import { LegacyPWAServiceWorkerMigration } from "@/shared/pwa/migrations/legacy-service-worker-migration";
import { Toaster } from "@/components/ui/sonner";

import "../globals.css";
import "katex/dist/katex.min.css";
import "streamdown/styles.css";

// Font-face registration only; which family a surface uses is set by the theme
// tokens in globals.css (`--font-sans` etc.), hence the namespaced variables.
// `display: "optional"` avoids the metric-fallback swap frame on cold start —
// Options are written out per call: next/font rejects spreads.
const jetBrainsMono = JetBrains_Mono({
  variable: "--font-jetbrains-mono",
  subsets: ["latin"],
  display: "optional",
  adjustFontFallback: false,
  fallback: ["monospace"],
});

export const metadata: Metadata = {
  formatDetection: {
    telephone: false,
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  maximumScale: 1,
  userScalable: false,
  themeColor: "#0f172a",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="zh-CN"
      className={`${jetBrainsMono.variable} h-full`}
      data-branding-pending="true"
      suppressHydrationWarning
    >
      <head>
        <ThemeBootstrapScript />
      </head>
      <body
        className="h-full min-h-svh overflow-hidden antialiased"
      >
        <BrandingProvider>
          <AppI18nProvider>
            <ThemeProvider>
                  <CapabilitiesProvider>
                    {children}
                    <AppVersionGuard />
                    <LegacyPWAServiceWorkerMigration />
                    <DevtoolsBrandBanner />
                  </CapabilitiesProvider>
                <Toaster />
            </ThemeProvider>
          </AppI18nProvider>
        </BrandingProvider>
      </body>
    </html>
  );
}
