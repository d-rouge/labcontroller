import { createFileRoute, redirect, useRouter } from "@tanstack/react-router"
import { isExpired } from "@/api/http"
import { ProtectedLayout } from "@/features/auth/protected-layout"
import { checkSession } from "@/features/auth/session"
import { SessionError, SessionLoading } from "@/features/auth/session-status"

export const Route = createFileRoute("/_protected")({
  beforeLoad: async ({ context, abortController }) => {
    try {
      const session = await checkSession(context.queryClient)
      abortController.signal.throwIfAborted()
      return { scope: session.scope }
    } catch (error) {
      abortController.signal.throwIfAborted()
      if (isExpired(error)) throw redirect({ to: "/login", replace: true })
      throw error
    }
  },
  pendingMs: 0,
  pendingMinMs: 0,
  pendingComponent: SessionLoading,
  errorComponent: ProtectedError,
  component: ProtectedRoute,
})

function ProtectedRoute() {
  const { scope } = Route.useRouteContext()
  return <ProtectedLayout scope={scope} />
}

function ProtectedError({ error }: { error: unknown }) {
  const router = useRouter()
  return <SessionError error={error} retry={() => void router.invalidate()} />
}
