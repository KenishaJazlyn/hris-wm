import type { Metadata } from "next";
import "./globals.css";
import "./cms-admin.css";
import "./hris-admin.css";
import { ToastProvider } from "@/components/toast";
import { LanguageContent, LanguageProvider } from "@/components/language";
export const metadata: Metadata = { title: { default: "People Space | WM Center", template: "%s | People Space" }, description: "People Space employee services and workspace." };
export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id"><body><LanguageProvider><LanguageContent><ToastProvider>{children}</ToastProvider></LanguageContent></LanguageProvider></body></html>;
}
