import type { QueryClient } from "@tanstack/react-query"
import { createRootRouteWithContext, Link, Outlet } from "@tanstack/react-router"

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
  component: Outlet,
  notFoundComponent: () => (
    <main className="grid min-h-dvh place-content-center gap-4 px-6">
      <h1 className="text-3xl font-semibold">Pagina non trovata</h1>
      <Link to="/login" className="underline underline-offset-4">Vai all’accesso</Link>
    </main>
  ),
})
