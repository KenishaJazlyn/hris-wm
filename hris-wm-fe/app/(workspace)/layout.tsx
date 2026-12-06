import { Workspace } from "@/components/workspace";
import { Suspense } from "react";
export default function WorkspaceLayout({ children }: { children: React.ReactNode }) { return <Suspense fallback={null}><Workspace>{children}</Workspace></Suspense>; }
