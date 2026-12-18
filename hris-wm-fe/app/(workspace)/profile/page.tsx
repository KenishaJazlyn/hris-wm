"use client";

import { useCallback, useEffect, useState } from "react";
import { EmptyState, LoadingState } from "@/components/admin-ui";
import { EmployeeProfileView, type EmployeeProfile } from "@/components/employee-profile-view";
import { PageHeading } from "@/components/workspace";
import { api, type User } from "@/lib/api";

type SelfProfileResponse = {
  linked: boolean;
  account: User;
  employee: EmployeeProfile | null;
};

export default function ProfilePage() {
  const [data, setData] = useState<SelfProfileResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      setData(await api<SelfProfileResponse>("me/profile"));
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <>
      <PageHeading eyebrow="MY ACCOUNT" title="My Profile" description="Data personal dan kepegawaian milik Anda (read-only)." />
      {loading ? (
        <LoadingState label="Memuat profil Anda…" />
      ) : error ? (
        <div className="state-panel error-panel" role="alert">
          <p>{error}</p>
          <button type="button" className="btn" onClick={() => void load()}>Coba Lagi</button>
        </div>
      ) : !data?.linked || !data.employee ? (
        <EmptyState title="Profil karyawan belum terhubung">
          Akun {data?.account?.email ? `(${data.account.email})` : ""} belum terhubung ke data karyawan di Employee Directory.
        </EmptyState>
      ) : (
        <EmployeeProfileView employee={data.employee} account={data.account} mode="self" />
      )}
    </>
  );
}
