import type { Metadata } from "next";
import Link from "next/link";
import { Geist, Geist_Mono } from "next/font/google";
import { SITE_DESCRIPTION, SITE_NAME, SITE_URL } from "@/lib/site";
import "./globals.css";

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: SITE_NAME,
    template: `%s · ${SITE_NAME}`,
  },
  description: SITE_DESCRIPTION,
  applicationName: SITE_NAME,
  openGraph: {
    type: "website",
    siteName: SITE_NAME,
    title: SITE_NAME,
    description: SITE_DESCRIPTION,
    url: "/",
  },
  twitter: {
    card: "summary",
    title: SITE_NAME,
    description: SITE_DESCRIPTION,
  },
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html
      lang="en"
      className={`${geistSans.variable} ${geistMono.variable} scheme-only-dark h-full antialiased`}
    >
      <body className="isolate min-h-dvh flex flex-col bg-bg text-fg">
        <header className="sticky top-0 z-30 bg-bg/85 backdrop-blur border-b hairline">
          <div className="mx-auto max-w-[1600px] px-4 sm:px-6 h-12 flex items-center justify-between gap-4">
            <Link
              href="/"
              className="flex items-baseline gap-2 group shrink-0"
              aria-label="Tracker home"
            >
              <span className="font-mono text-[0.6875rem] tracking-[0.18em] uppercase text-muted group-hover:text-fg">
                Tracker
              </span>
              <span className="font-mono text-[0.6875rem] text-faint max-sm:hidden">
                / index
              </span>
            </Link>
            <nav
              aria-label="Primary"
              className="flex items-center gap-1 text-sm overflow-x-auto"
            >
              <NavLink href="/">Trackers</NavLink>
              <NavLink href="/search">Search</NavLink>
              <NavLink href="/stats">Stats</NavLink>
              <NavLink href="/admin">Admin</NavLink>
            </nav>
          </div>
        </header>
        <main className="flex-1">{children}</main>
      </body>
    </html>
  );
}

function NavLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link
      href={href}
      className="px-2.5 py-1.5 rounded-md text-muted hover:text-fg hover:bg-fg/[0.06]"
    >
      {children}
    </Link>
  );
}
