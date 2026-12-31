import { Link, linkOptions } from "@tanstack/react-router"
import { Bot, ChartLine, MessageCircleQuestionMark, NotebookPen, Wallet } from "lucide-react"
import { Card, CardDescription, CardHeader } from "@/components/ui/card"

const modules = linkOptions([
  { to: "/bots", title: "Bot", description: "Crea i tuoi bot e scegline mercato, strategia e limiti di rischio.", icon: Bot },
  { to: "/portfolio", title: "Portafoglio", description: "Vedi insieme capitale, posizioni e risultati di tutti i tuoi bot.", icon: Wallet },
  { to: "/analysis", title: "Analisi", description: "Scopri quando, dove e perché le operazioni chiuse guadagnano o perdono.", icon: ChartLine },
  { to: "/journal", title: "Journal", description: "Annota idee, errori e decisioni, e ritrovali per giorno, etichetta o bot.", icon: NotebookPen },
  { to: "/assistant", title: "Assistente", description: "Fai domande sui tuoi bot e risultati, e controlla da quali dati viene ogni risposta.", icon: MessageCircleQuestionMark },
])

export function DashboardScreen() {
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-12 md:px-10 md:py-18">
      <h1 className="text-4xl font-semibold tracking-[-0.06em] md:text-5xl">Dashboard</h1>
      <ul className="mt-8 grid gap-5 sm:grid-cols-2 lg:max-w-4xl">
        {modules.map(({ title, description, icon: Icon, ...link }) => (
          <li key={link.to}>
            <Card className="relative h-full [--card-spacing:--spacing(6)] hover:bg-muted/50">
              <CardHeader className="gap-3">
                <span className="grid size-10 place-items-center rounded-lg bg-secondary text-primary">
                  <Icon aria-hidden="true" className="size-5" />
                </span>
                <h2 className="text-base font-semibold">
                  <Link {...link} className="outline-none after:absolute after:inset-0 after:rounded-xl focus-visible:after:ring-3 focus-visible:after:ring-ring focus-visible:after:ring-inset">
                    {title}
                  </Link>
                </h2>
                <CardDescription>{description}</CardDescription>
              </CardHeader>
            </Card>
          </li>
        ))}
      </ul>
    </main>
  )
}
