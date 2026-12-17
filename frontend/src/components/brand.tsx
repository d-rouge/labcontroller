import { Layers3 } from "lucide-react"

export function Brand({ inverse = false }: { inverse?: boolean }) {
  return (
    <div className="flex items-center gap-3 text-[15px] font-semibold tracking-[-0.025em]">
      <span className={inverse
        ? "grid size-9 place-items-center rounded-lg bg-accent-light text-panel"
        : "grid size-9 place-items-center rounded-lg bg-primary text-primary-foreground"}>
        <Layers3 aria-hidden="true" className="size-5" strokeWidth={1.7} />
      </span>
      <span>LabController</span>
    </div>
  )
}
