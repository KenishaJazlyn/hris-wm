"use client";
import { createContext, useCallback, useContext, useMemo, useState } from "react";

type ToastItem = { id: number; message: string; type: "success" | "error" };
const ToastContext = createContext<(message: string, type?: ToastItem["type"]) => void>(() => {});

export function ToastProvider({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([]);
  const show = useCallback((message: string, type: ToastItem["type"] = "error") => {
    const id = Date.now() + Math.random();
    setItems((current) => [...current, { id, message, type }]);
    window.setTimeout(() => setItems((current) => current.filter((item) => item.id !== id)), 4500);
  }, []);
  const value = useMemo(() => show, [show]);
  return <ToastContext.Provider value={value}>{children}<div className="shared-toast-stack" aria-live="polite">{items.map((item) => <div className={`shared-toast ${item.type}`} role="status" key={item.id}><span>{item.type === "success" ? "✓" : "!"}</span>{item.message}<button type="button" aria-label="Tutup notifikasi" onClick={() => setItems((current) => current.filter((x) => x.id !== item.id))}>×</button></div>)}</div></ToastContext.Provider>;
}

export function useToast() { return useContext(ToastContext); }
