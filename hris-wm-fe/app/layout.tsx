import type { Metadata } from "next";
import "./globals.css";
import "./cms-admin.css";
import "./hris-admin.css";
import "./prototype-ui.css";
import { ToastProvider } from "@/components/toast";
export const metadata: Metadata = {
  title: { default: "People Space | WM Center", template: "%s | People Space" },
  description: "People Space employee services and workspace.",
  icons: {
    icon: "/brand/peeps-logo.jpg",
    apple: "/brand/peeps-logo.jpg",
  },
};
export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="id"><body><ToastProvider>{children}</ToastProvider></body></html>;
}
