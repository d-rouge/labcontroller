import { LayoutDashboard } from "lucide-react"
import { Card, CardDescription, CardHeader } from "@/components/ui/card"

export function DashboardScreen() {
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-12 md:px-10 md:py-18">
      <h1 className="text-4xl font-semibold tracking-[-0.06em] md:text-5xl">Dashboard</h1>
      <Card className="mt-8 max-w-lg [--card-spacing:--spacing(6)]">
        <CardHeader className="gap-3">
          <span className="grid size-10 place-items-center rounded-lg bg-secondary text-primary">
            <LayoutDashboard aria-hidden="true" className="size-5" />
          </span>
          <h2 className="text-base font-semibold">Nessun modulo disponibile</h2>
          <CardDescription>Qui compariranno i moduli del pannello quando saranno disponibili.</CardDescription>
        </CardHeader>
      </Card>
    </main>
  )
}
