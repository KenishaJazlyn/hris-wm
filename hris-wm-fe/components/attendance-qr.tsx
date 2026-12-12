"use client";

import { useEffect, useState } from "react";

export function QRGraphic({ value }: { value: string }) {
  const [image, setImage] = useState<{ path: string; size: number } | null>(null);
  useEffect(() => {
    let active = true;
    const render = () => {
      const QR = (window as unknown as { AttQR?: new (type: number, level: number) => { addData: (text: string) => void; make: () => void; getModuleCount: () => number; isDark: (row: number, col: number) => boolean } }).AttQR;
      if (!active || !QR) return;
      const code = new QR(-1, 1); code.addData(value); code.make();
      const size = code.getModuleCount(); let path = "";
      for (let row = 0; row < size; row++) for (let col = 0; col < size; col++) if (code.isDark(row, col)) path += `M${col + 4},${row + 4}h1v1h-1z`;
      setImage({ path, size: size + 8 });
    };
    if ((window as unknown as { AttQR?: unknown }).AttQR) render();
    else { let script = document.querySelector<HTMLScriptElement>("script[data-attendance-qr]"); if (!script) { script = document.createElement("script"); script.src = "/attendance-qr.js"; script.dataset.attendanceQr = "true"; document.body.appendChild(script); } script.addEventListener("load", render); }
    return () => { active = false; };
  }, [value]);
  return image ? <svg className="attendance-qr" viewBox={`0 0 ${image.size} ${image.size}`} role="img" aria-label="QR permanen cabang"><rect width={image.size} height={image.size} fill="white"/><path d={image.path} fill="#172c49"/></svg> : <p>Membuat QR…</p>;
}
