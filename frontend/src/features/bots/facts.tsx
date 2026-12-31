import type { ReactNode } from "react"

export type Fact = [label: string, value: ReactNode]

export function Facts({ title, rows, level: Heading = "h3" }: { title: string; rows: Fact[]; level?: "h2" | "h3" }) {
  return (
    <section>
      <Heading className="font-semibold">{title}</Heading>
      <dl className="mt-3 divide-y divide-border border-y border-border text-sm">
        {rows.map(([label, value]) => (
          <div key={label} className="flex justify-between gap-4 py-2.5">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="text-right font-medium tabular-nums">{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
