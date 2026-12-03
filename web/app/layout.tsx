import type { Metadata } from "next";
import "./globals.css";

export const metadata: Metadata = {
  title: "Omarchy Setup Scanner & Auto-Config — v1 Concept",
  description:
    "Move from Windows (WSL2) or Linux to Omarchy without rebuilding your theme, dev runtimes, AI agents, or Git repos by hand.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en" className="h-full antialiased">
      <body className="min-h-full flex flex-col font-sans">{children}</body>
    </html>
  );
}
