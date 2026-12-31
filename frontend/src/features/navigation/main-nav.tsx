import { Link, linkOptions } from "@tanstack/react-router"

// Each section also needs its path in browserSections, in backend/internal/web/site.go.
const links = linkOptions([
  { to: "/dashboard", label: "Dashboard" },
  { to: "/bots", label: "Bot" },
  { to: "/exchange-accounts", label: "Conti" },
  { to: "/portfolio", label: "Portafoglio" },
  { to: "/analysis", label: "Analisi" },
  { to: "/backtests", label: "Backtest" },
  { to: "/journal", label: "Journal" },
  { to: "/assistant", label: "Assistente" },
])

export function MainNav() {
  return (
    <nav aria-label="Principale" className="order-last w-full sm:order-none sm:mr-auto sm:w-auto">
      <ul className="-mx-3 flex flex-wrap gap-1">
        {links.map(({ label, ...link }) => (
          <li key={link.to}>
            <Link {...link} className="inline-flex h-10 items-center rounded-lg px-3 text-sm font-medium text-muted-foreground outline-none hover:bg-muted hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring aria-[current=page]:bg-secondary aria-[current=page]:text-foreground">
              {label}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}
