import { createFileRoute } from "@tanstack/react-router"
import { ExchangeAccountsScreen } from "@/features/exchange/accounts-screen"

export const Route = createFileRoute("/_protected/exchange-accounts")({ component: ExchangeAccountsPage })

function ExchangeAccountsPage() {
  const { scope } = Route.useRouteContext()
  return <ExchangeAccountsScreen scope={scope} />
}
