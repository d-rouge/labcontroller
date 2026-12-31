import { createFileRoute } from "@tanstack/react-router"
import { PortfolioScreen } from "@/features/portfolio/portfolio-screen"

export const Route = createFileRoute("/_protected/portfolio")({ component: PortfolioPage })

function PortfolioPage() {
  const { scope } = Route.useRouteContext()
  return <PortfolioScreen scope={scope} />
}
