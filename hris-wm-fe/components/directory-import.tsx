"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { useToast } from "@/components/toast";
import { ConfirmationModal } from "@/components/admin-ui";

const fields = [
  ["firstName", "Nama depan"],
  ["lastName", "Nama belakang"],
  ["email", "Email perusahaan"],
  ["personalEmail", "Email pribadi"],
  ["phone", "No. HP"],
  ["birthPlace", "Tempat lahir"],
  ["birthday", "Tanggal lahir"],
  ["gender", "Jenis kelamin"],
  ["religion", "Agama (opsional)"],
  ["maritalStatus", "Status pernikahan (opsional)"],
  ["bloodType", "Golongan darah (opsional)"],
  ["nik", "NIK"],
  ["ktpProvince", "Provinsi KTP"],
  ["ktpRegency", "Kab/Kota KTP"],
  ["ktpDistrict", "Kecamatan KTP"],
  ["ktpVillage", "Kel/Desa KTP"],
  ["ktpStreet", "Alamat jalan KTP"],
  ["ktpPostal", "Kode pos KTP"],
  ["domicileProvince", "Provinsi Domisili (opsional)"],
  ["domicileRegency", "Kab/Kota Domisili (opsional)"],
  ["domicileDistrict", "Kecamatan Domisili (opsional)"],
  ["domicileVillage", "Kel/Desa Domisili (opsional)"],
  ["domicileStreet", "Alamat jalan Domisili (opsional)"],
  ["domicilePostal", "Kode pos Domisili (opsional)"],
  ["department", "Divisi"],
  ["position", "Posisi"],
  ["branchName", "Nama cabang"],
  ["employmentType", "Tipe pekerjaan"],
  ["joinDate", "Tanggal bergabung"],
  ["contractEnd", "Akhir kontrak"],
  ["bankName", "Nama Bank (opsional)"],
  ["bankAccountNumber", "No. Rekening (opsional)"],
  ["bankAccountHolder", "Nama Pemilik Rekening (opsional)"],
  ["npwp", "NPWP (opsional)"],
  ["ptkpStatus", "Status PTKP (opsional)"],
  ["bpjsKesehatan", "No. BPJS Kesehatan (opsional)"],
  ["bpjsKetenagakerjaan", "No. BPJS Ketenagakerjaan (opsional)"],
] as const;

type Key = typeof fields[number][0];
type Row = Record<Key, string>;
type Issue = { row: number; field: string; message: string; severity: "error" | "warning" };
type Preview = {
  issues: Issue[];
  count: number;
  valid: boolean;
  validRows?: number;
  invalidRows?: number;
  created: number;
  failed?: { row: number; status: string; message: string }[];
};
type Branch = { id: string; name: string; status: string };

const TEXT_COLUMNS = new Set<Key>(["phone", "nik", "ktpPostal", "birthday", "joinDate", "contractEnd"]);
const DATE_COLUMNS = new Set<Key>(["birthday", "joinDate", "contractEnd"]);
const MAX_IMPORT_BYTES = 2_000_000;
const MAX_IMPORT_ROWS = 200;

const FIELD_NOTES: Partial<Record<Key, string>> = {
  phone: "Format teks (mis. 081234567890) agar angka 0 di depan tidak hilang.",
  birthday: "Format tanggal YYYY-MM-DD (mis. 1995-08-17).",
  nik: "Wajib 16 digit angka (format teks).",
  ktpPostal: "Wajib 5 digit angka (format teks).",
  branchName: "Harus cocok persis dengan nama cabang aktif (lihat sheet Cabang Aktif).",
  employmentType: "Pilih: Permanent, Contract, atau Intern.",
  joinDate: "Format tanggal YYYY-MM-DD (mis. 2025-01-02).",
  contractEnd: "Wajib jika bukan Permanent. Format YYYY-MM-DD.",
};

const FIELD_WIDTHS: Record<Key, number> = {
  firstName: 18,
  lastName: 18,
  email: 28,
  personalEmail: 28,
  phone: 18,
  birthPlace: 18,
  birthday: 15,
  gender: 16,
  religion: 16,
  maritalStatus: 18,
  bloodType: 14,
  nik: 22,
  ktpProvince: 20,
  ktpRegency: 22,
  ktpDistrict: 20,
  ktpVillage: 20,
  ktpStreet: 30,
  ktpPostal: 14,
  domicileProvince: 20,
  domicileRegency: 22,
  domicileDistrict: 20,
  domicileVillage: 20,
  domicileStreet: 30,
  domicilePostal: 14,
  department: 18,
  position: 22,
  branchName: 22,
  employmentType: 18,
  joinDate: 16,
  contractEnd: 16,
  bankName: 20,
  bankAccountNumber: 22,
  bankAccountHolder: 24,
  npwp: 22,
  ptkpStatus: 14,
  bpjsKesehatan: 22,
  bpjsKetenagakerjaan: 22,
};

function detectCSVDelimiter(text: string): "," | ";" {
  const firstLine = text.split(/\r?\n/, 1)[0] ?? "";
  let commas = 0;
  let semicolons = 0;
  let quoted = false;
  for (let i = 0; i < firstLine.length; i++) {
    const ch = firstLine[i];
    if (ch === '"') {
      if (quoted && firstLine[i + 1] === '"') i++;
      else quoted = !quoted;
    } else if (!quoted) {
      if (ch === ",") commas++;
      else if (ch === ";") semicolons++;
    }
  }
  return semicolons > commas ? ";" : ",";
}

function parseCSV(text: string): string[][] {
  const delimiter = detectCSVDelimiter(text);
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '"') {
      if (quoted && text[i + 1] === '"') {
        cell += '"';
        i++;
      } else {
        quoted = !quoted;
      }
    } else if (ch === delimiter && !quoted) {
      row.push(cell);
      cell = "";
    } else if ((ch === "\n" || ch === "\r") && !quoted) {
      if (ch === "\r" && text[i + 1] === "\n") i++;
      row.push(cell);
      if (row.some((value) => value.trim())) rows.push(row);
      row = [];
      cell = "";
    } else {
      cell += ch;
    }
  }
  if (quoted) throw new Error("CSV memiliki tanda kutip yang belum ditutup.");
  row.push(cell);
  if (row.some((value) => value.trim())) rows.push(row);
  return rows;
}

function formatDateUTC(date: Date): string {
  const y = String(date.getUTCFullYear()).padStart(4, "0");
  const m = String(date.getUTCMonth() + 1).padStart(2, "0");
  const d = String(date.getUTCDate()).padStart(2, "0");
  return `${y}-${m}-${d}`;
}

function excelCellToString(value: unknown, key?: Key): string {
  if (value === null || value === undefined) return "";
  if (value instanceof Date) return formatDateUTC(value);
  if (typeof value === "string") return value.trim();
  if (typeof value === "number") {
    if (key && DATE_COLUMNS.has(key) && Number.isFinite(value)) {
      const utcMs = Math.round((value - 25569) * 86400 * 1000);
      return formatDateUTC(new Date(utcMs));
    }
    return Number.isInteger(value) ? value.toFixed(0) : String(value);
  }
  if (typeof value === "boolean") return value ? "true" : "false";
  if (typeof value === "object") {
    const obj = value as {
      text?: unknown;
      result?: unknown;
      richText?: Array<{ text?: string }>;
    };
    if (Array.isArray(obj.richText)) {
      return obj.richText.map((part) => part.text ?? "").join("").trim();
    }
    if (obj.result !== undefined) return excelCellToString(obj.result, key);
    if (obj.text !== undefined) return excelCellToString(obj.text, key);
  }
  return String(value).trim();
}

async function parseXLSX(file: File): Promise<string[][]> {
  const ExcelJS = (await import("exceljs")).default;
  const workbook = new ExcelJS.Workbook();
  const buffer = await file.arrayBuffer();
  await workbook.xlsx.load(buffer);
  const sheet = workbook.getWorksheet("Template Karyawan") ?? workbook.worksheets[0];
  if (!sheet) throw new Error("File Excel tidak memiliki worksheet.");

  const expected = fields.map(([key]) => key);
  const rows: string[][] = [];
  sheet.eachRow({ includeEmpty: false }, (row, rowNumber) => {
    const cells = expected.map((key, idx) =>
      excelCellToString(row.getCell(idx + 1).value, rowNumber === 1 ? undefined : key)
    );
    if (cells.some((value) => value.trim())) rows.push(cells);
  });
  return rows;
}

export async function downloadEmployeeTemplate(branches: Branch[] = []): Promise<void> {
  const ExcelJS = (await import("exceljs")).default;
  const workbook = new ExcelJS.Workbook();
  workbook.creator = "WM Center HRIS";
  workbook.created = new Date();

  const sheet = workbook.addWorksheet("Template Karyawan", {
    views: [{ state: "frozen", ySplit: 1 }],
  });

  sheet.columns = fields.map(([key]) => ({
    header: key,
    key,
    width: FIELD_WIDTHS[key],
    style: TEXT_COLUMNS.has(key) ? { numFmt: "@" } : undefined,
  }));

  const headerRow = sheet.getRow(1);
  headerRow.height = 24;
  headerRow.eachCell((cell, colNumber) => {
    const key = fields[colNumber - 1][0];
    cell.font = { bold: true, color: { argb: "FF1E293B" } };
    cell.fill = {
      type: "pattern",
      pattern: "solid",
      fgColor: { argb: "FFE2E8F0" },
    };
    cell.alignment = { vertical: "middle" };
    cell.numFmt = "@";
    const note = FIELD_NOTES[key];
    if (note) cell.note = note;
  });

  const activeBranches = branches
    .filter((branch) => branch.status === "Active" && branch.name.trim())
    .map((branch) => branch.name.trim());

  if (activeBranches.length > 0) {
    const branchSheet = workbook.addWorksheet("Cabang Aktif");
    branchSheet.columns = [{ header: "Nama Cabang", key: "name", width: 32 }];
    const bHeader = branchSheet.getRow(1);
    bHeader.font = { bold: true, color: { argb: "FF1E293B" } };
    bHeader.fill = {
      type: "pattern",
      pattern: "solid",
      fgColor: { argb: "FFE2E8F0" },
    };
    activeBranches.forEach((name) => branchSheet.addRow({ name }));
  }

  const branchColIndex = fields.findIndex(([key]) => key === "branchName") + 1;
  const typeColIndex = fields.findIndex(([key]) => key === "employmentType") + 1;
  for (let rowNum = 2; rowNum <= MAX_IMPORT_ROWS + 1; rowNum++) {
    for (const [colIdx, [key]] of fields.entries()) {
      if (TEXT_COLUMNS.has(key)) {
        sheet.getCell(rowNum, colIdx + 1).numFmt = "@";
      }
    }
    if (activeBranches.length > 0) {
      sheet.getCell(rowNum, branchColIndex).dataValidation = {
        type: "list",
        allowBlank: true,
        formulae: [`'Cabang Aktif'!$A$2:$A$${activeBranches.length + 1}`],
        showErrorMessage: true,
        errorTitle: "Cabang tidak valid",
        error: "Pilih nama cabang dari daftar Cabang Aktif.",
      };
    }
    sheet.getCell(rowNum, typeColIndex).dataValidation = {
      type: "list",
      allowBlank: true,
      formulae: ['"Permanent,Contract,Intern"'],
      showErrorMessage: true,
      errorTitle: "Tipe pekerjaan tidak valid",
      error: "Pilih Permanent, Contract, atau Intern.",
    };
  }

  const guideSheet = workbook.addWorksheet("Panduan");
  guideSheet.columns = [
    { header: "Header Kolom", key: "key", width: 20 },
    { header: "Keterangan", key: "label", width: 24 },
    { header: "Catatan / Format", key: "note", width: 60 },
  ];
  const gHeader = guideSheet.getRow(1);
  gHeader.font = { bold: true, color: { argb: "FF1E293B" } };
  gHeader.fill = {
    type: "pattern",
    pattern: "solid",
    fgColor: { argb: "FFE2E8F0" },
  };
  fields.forEach(([key, label]) => {
    guideSheet.addRow({
      key,
      label,
      note: FIELD_NOTES[key] ?? "Wajib diisi. Jangan ubah nama header di baris 1.",
    });
  });

  const buffer = await workbook.xlsx.writeBuffer();
  const blob = new Blob([buffer], {
    type: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
  });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "template_import_karyawan.xlsx";
  link.click();
  URL.revokeObjectURL(url);
}

export function downloadEmployeeCsvTemplate(): void {
  const header = fields.map(([key]) => key).join(",");
  const csv = "\uFEFF" + header + "\r\n";
  const url = URL.createObjectURL(new Blob([csv], { type: "text/csv;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = "template_import_karyawan.csv";
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function DirectoryImport({
  branches,
  onClose,
  onImported,
}: {
  branches: Branch[];
  onClose: () => void;
  onImported: () => void;
}) {
  const toast = useToast();
  const [rows, setRows] = useState<Row[]>([]);
  const [preview, setPreview] = useState<Preview | null>(null);
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [fileName, setFileName] = useState("");

  useEffect(() => {
    if (!rows.length) {
      setPreview(null);
      return;
    }
    let cancelled = false;
    setChecking(true);
    const timer = setTimeout(() => {
      api<Preview>("directory/employees/import/preview", "POST", { rows })
        .then((value) => {
          if (!cancelled) setPreview(value);
        })
        .catch((error) => {
          if (!cancelled) {
            setPreview(null);
            toast((error as Error).message);
          }
        })
        .finally(() => {
          if (!cancelled) setChecking(false);
        });
    }, 350);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [rows, toast]);

  async function loadFile(file: File) {
    try {
      if (file.size > MAX_IMPORT_BYTES) throw new Error("File maksimal 2 MB.");
      const lowerName = file.name.toLowerCase();
      const isXlsx = lowerName.endsWith(".xlsx");
      const isCsv = lowerName.endsWith(".csv");
      if (!isXlsx && !isCsv) {
        throw new Error("Format file tidak didukung. Gunakan file .xlsx atau .csv.");
      }

      const parsed = isXlsx
        ? await parseXLSX(file)
        : parseCSV((await file.text()).replace(/^\uFEFF/, ""));

      if (!parsed.length) throw new Error("File kosong.");
      const header = parsed[0].map((value) => value.trim());
      const expected = fields.map(([key]) => key);
      if (
        header.length !== expected.length ||
        expected.some((key, index) => header[index] !== key)
      ) {
        throw new Error(
          "Header file tidak sesuai template. Unduh template Excel terbaru dan isi kolom tanpa mengubah header."
        );
      }
      if (parsed.length < 2 || parsed.length > MAX_IMPORT_ROWS + 1) {
        throw new Error(`Isi 1 sampai ${MAX_IMPORT_ROWS} baris karyawan.`);
      }
      const next = parsed.slice(1).map((cells, index) => {
        if (cells.length !== expected.length) {
          throw new Error(`Baris ${index + 2}: jumlah kolom tidak sesuai template.`);
        }
        return Object.fromEntries(expected.map((key, j) => [key, cells[j].trim()])) as Row;
      });
      setRows(next);
      setFileName(file.name);
      setPreview(null);
    } catch (error) {
      toast((error as Error).message);
    }
  }

  function edit(index: number, key: Key, value: string) {
    setRows((current) =>
      current.map((row, i) => (i === index ? { ...row, [key]: value } : row))
    );
    setPreview(null);
  }

  async function importRows() {
    if (!preview || checking || busy || !eligibleCount) return;
    setBusy(true);
    try {
      const response = await api<Preview>("directory/employees/import", "POST", { rows });
      if (response.failed?.length) {
        setPreview({ ...response, valid: false });
        setConfirm(false);
        toast(
          `${response.created} berhasil; ${response.failed.length} baris gagal. Periksa hasil per baris.`
        );
        if (response.created > 0) onImported();
        return;
      }
      if (!response.valid && response.created === 0) {
        setPreview(response);
        setConfirm(false);
        toast("Tidak ada baris yang dapat diimpor. Periksa validasi terbaru.");
        return;
      }
      toast(`${response.created} dari ${rows.length} baris berhasil diimpor.`, "success");
      setConfirm(false);
      onImported();
    } catch (error) {
      setConfirm(false);
      toast((error as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const errors = preview?.issues.filter((issue) => issue.severity === "error") ?? [];
  const warnings = preview?.issues.filter((issue) => issue.severity === "warning") ?? [];
  const blockedRows = new Set([...errors, ...warnings].map((issue) => issue.row - 1));
  const eligibleCount = preview ? rows.length - blockedRows.size : 0;

  return (
    <>
      <div
        className="admin-modal-backdrop directory-import-backdrop"
        role="presentation"
        onClick={() => !busy && onClose()}
      >
        <section
          className="admin-modal directory-import-modal"
          role="dialog"
          aria-modal="true"
          aria-labelledby="directory-import-title"
          onClick={(event) => event.stopPropagation()}
        >
          <div className="admin-modal-head">
            <div>
              <h2 id="directory-import-title">Import karyawan (Excel / CSV)</h2>
              <p>
                Mendukung file .xlsx dan .csv. Maksimal {MAX_IMPORT_ROWS} karyawan per file.
                Baris valid diproses terpisah.
              </p>
            </div>
            <button
              className="admin-icon-button"
              type="button"
              aria-label="Tutup impor"
              disabled={busy}
              onClick={onClose}
            >
              ×
            </button>
          </div>
          <div className="directory-import-tools">
            {rows.length === 0 && (
              <>
                <button
                  className="btn"
                  type="button"
                  onClick={() => void downloadEmployeeTemplate(branches)}
                >
                  Template Excel (.xlsx)
                </button>
                <button
                  className="btn"
                  type="button"
                  onClick={() => downloadEmployeeCsvTemplate()}
                >
                  Template CSV (.csv)
                </button>
              </>
            )}
            <label className="btn primary">
              {fileName || "Pilih file Excel / CSV"}
              <input
                type="file"
                accept=".xlsx,.csv,text/csv,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
                hidden
                onChange={(event) => {
                  const file = event.target.files?.[0];
                  if (file) void loadFile(file);
                  event.target.value = "";
                }}
              />
            </label>
          </div>
          <datalist id="directory-branch-names">
            {branches
              .filter((branch) => branch.status === "Active")
              .map((branch) => (
                <option key={branch.id} value={branch.name} />
              ))}
          </datalist>
          {rows.length > 0 && (
            <>
              <div className="directory-import-summary">
                <strong>
                  {checking ? "Memvalidasi data…" : `${eligibleCount} baris siap diimpor`}
                </strong>
                <span>
                  {checking
                    ? "Mohon tunggu"
                    : preview
                      ? `${rows.length - eligibleCount} baris dilewati · ${errors.length} error · ${warnings.length} peringatan`
                      : "Menunggu validasi…"}
                </span>
              </div>
              {preview?.issues.length ? (
                <div className="directory-import-issues" role="status">
                  {preview.issues.map((issue, index) => (
                    <p
                      key={`${issue.row}-${issue.field}-${index}`}
                      className={issue.severity}
                    >
                      <strong>
                        Baris {issue.row} ·{" "}
                        {fields.find(([key]) => key === issue.field)?.[1] || issue.field}:
                      </strong>{" "}
                      {issue.message}
                    </p>
                  ))}
                </div>
              ) : (
                preview && <p className="directory-import-ok">Semua baris lolos validasi.</p>
              )}
              <div className="table-scroll directory-import-table">
                <table>
                  <thead>
                    <tr>
                      <th>No.</th>
                      {fields.map(([key, label]) => (
                        <th key={key}>{label}</th>
                      ))}
                      <th>Aksi</th>
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row, index) => (
                      <tr key={index}>
                        <td>{index + 1}</td>
                        {fields.map(([key]) => (
                          <td key={key}>
                            {key === "branchName" ? (
                              <select
                                aria-label={`Baris ${index + 1} Nama cabang`}
                                value={row[key]}
                                onChange={(event) => edit(index, key, event.target.value)}
                              >
                                <option value="">Pilih cabang</option>
                                {row[key] &&
                                  !branches.some(
                                    (b) =>
                                      b.status === "Active" &&
                                      b.name.toLowerCase() === row[key].toLowerCase(),
                                  ) && <option value={row[key]}>{row[key]} (tidak valid)</option>}
                                {branches
                                  .filter((branch) => branch.status === "Active")
                                  .map((branch) => (
                                    <option key={branch.id} value={branch.name}>
                                      {branch.name}
                                    </option>
                                  ))}
                              </select>
                            ) : key === "employmentType" ? (
                              <select
                                aria-label={`Baris ${index + 1} Tipe pekerjaan`}
                                value={row[key]}
                                onChange={(event) => edit(index, key, event.target.value)}
                              >
                                <option value="">Pilih tipe</option>
                                {["Permanent", "Contract", "Intern"].map((value) => (
                                  <option key={value}>{value}</option>
                                ))}
                              </select>
                            ) : (
                              <input
                                aria-label={`Baris ${index + 1} ${key}`}
                                value={row[key]}
                                onChange={(event) => edit(index, key, event.target.value)}
                              />
                            )}
                          </td>
                        ))}
                        <td>
                          <button
                            className="btn sm danger"
                            type="button"
                            onClick={() => {
                              setRows((current) => current.filter((_, i) => i !== index));
                              setPreview(null);
                            }}
                          >
                            Hapus
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
          <div className="admin-modal-actions">
            <button className="btn" type="button" disabled={busy} onClick={onClose}>
              Batal
            </button>
            <button
              className="btn primary"
              type="button"
              disabled={!eligibleCount || checking || busy}
              onClick={() => setConfirm(true)}
            >
              Tinjau konfirmasi · {eligibleCount}
            </button>
          </div>
        </section>
      </div>
      {confirm && (
        <ConfirmationModal
          title={`Import ${eligibleCount} karyawan?`}
          description={`${eligibleCount} baris tanpa error atau peringatan akan diproses. ${rows.length - eligibleCount} baris dengan masalah akan dilewati. Data divalidasi ulang sebelum penyimpanan.`}
          confirmLabel="Konfirmasi import"
          busy={busy}
          onCancel={() => setConfirm(false)}
          onConfirm={() => void importRows()}
        >
          <div className="table-scroll directory-import-confirm-table">
            <table>
              <thead>
                <tr>
                  <th>No.</th>
                  <th>Nama</th>
                  <th>Email</th>
                  <th>NIK</th>
                  <th>Cabang</th>
                  <th>Aksi</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row, index) =>
                  blockedRows.has(index) ? null : (
                    <tr key={index}>
                      <td>{index + 1}</td>
                      <td>
                        {row.firstName} {row.lastName}
                      </td>
                      <td>{row.email}</td>
                      <td>{row.nik}</td>
                      <td>{row.branchName}</td>
                      <td>
                        <div className="directory-row-actions">
                          <button
                            className="btn sm"
                            type="button"
                            disabled={busy}
                            onClick={() => setConfirm(false)}
                          >
                            Edit
                          </button>
                          <button
                            className="btn sm danger"
                            type="button"
                            disabled={busy}
                            onClick={() => {
                              setRows((current) => current.filter((_, i) => i !== index));
                              setPreview(null);
                              setConfirm(false);
                            }}
                          >
                            Hapus
                          </button>
                        </div>
                      </td>
                    </tr>
                  )
                )}
              </tbody>
            </table>
          </div>
        </ConfirmationModal>
      )}
    </>
  );
}
