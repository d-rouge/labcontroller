import { cn } from "@/lib/utils"
import type { RunStatus } from "./run-status"

const dots = { active: "bg-ring", idle: "border border-muted-foreground", problem: "bg-destructive" }

export function StatusBadge({ status: { label, tone } }: { status: RunStatus }) {
  return (
    <span className={cn("inline-flex items-center gap-2 text-sm font-medium", tone === "problem" && "text-destructive")}>
      <span aria-hidden="true" className={cn("size-2.5 shrink-0 rounded-full", dots[tone])} />
      {label}
    </span>
  )
}
