import type { Metadata } from "next";

// The admin page is a client component, so its metadata lives here. No embed
// metadata on purpose — the admin surface is not meant to be shared — and
// crawlers are told to stay out.
export const metadata: Metadata = {
  title: "Admin",
  robots: { index: false, follow: false },
};

export default function AdminLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return children;
}
