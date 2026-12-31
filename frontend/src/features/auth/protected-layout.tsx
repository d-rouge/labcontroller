import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Outlet, useRouter } from "@tanstack/react-router"
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react"
import { LogOut } from "lucide-react"
import { endSession, isExpired } from "@/api/http"
import { Brand } from "@/components/brand"
import { Button } from "@/components/ui/button"
import { MainNav } from "@/features/navigation/main-nav"
import { purgePrivateData, sessionQuery } from "./session"
import { SessionError, SessionLoading } from "./session-status"

export function ProtectedLayout({ scope }: { scope: string }) {
  const router = useRouter()
  const client = useQueryClient()
  const query = useQuery(sessionQuery)
  const { refetch } = query
  const channel = useRef<BroadcastChannel>(null)
  const announced = useRef(false)
  const logoutRequest = useRef<AbortController>(null)
  const [signingOut, setSigningOut] = useState(false)
  const [logoutError, setLogoutError] = useState<unknown>(null)
  const focused = useRef<Element>(null)

  const recheck = useCallback(() => {
    if (!logoutRequest.current) {
      // Hiding the view drops the focus. It returns to this element after the check.
      if (document.activeElement?.closest("[data-private]")) focused.current = document.activeElement
      void refetch({ cancelRefetch: false })
    }
  }, [refetch])

  useEffect(() => {
    const freeze = () => { document.documentElement.dataset.sessionFrozen = "true" }
    const restore = (event: PageTransitionEvent) => { if (event.persisted) recheck() }
    const visible = () => { if (document.visibilityState === "visible") recheck() }
    const authChannel = "BroadcastChannel" in window ? new BroadcastChannel("labcontroller-auth") : null
    channel.current = authChannel
    authChannel?.addEventListener("message", recheck)
    if (!announced.current) {
      announced.current = true
      authChannel?.postMessage("session-changed")
    }
    window.addEventListener("pagehide", freeze)
    window.addEventListener("pageshow", restore)
    window.addEventListener("focus", visible)
    window.addEventListener("online", visible)
    document.addEventListener("visibilitychange", visible)
    return () => {
      channel.current = null
      authChannel?.close()
      window.removeEventListener("pagehide", freeze)
      window.removeEventListener("pageshow", restore)
      window.removeEventListener("focus", visible)
      window.removeEventListener("online", visible)
      document.removeEventListener("visibilitychange", visible)
    }
  }, [recheck])

  useEffect(() => {
    if (!query.data || query.isError) return
    const delay = Math.max(0, Date.parse(query.data.expiresAt) - Date.now())
    const timer = window.setTimeout(recheck, delay)
    return () => window.clearTimeout(timer)
  }, [query.data, query.isError, recheck])

  const expired = query.isError && isExpired(query.error)
  const changed = query.isSuccess && query.data.scope !== scope
  const viewReady = query.isSuccess && !query.isFetching && !changed
  useLayoutEffect(() => {
    if (viewReady) delete document.documentElement.dataset.sessionFrozen
  }, [query.dataUpdatedAt, viewReady])

  useLayoutEffect(() => {
    if (!viewReady) return
    const element = focused.current
    focused.current = null
    if (element instanceof HTMLElement && document.activeElement === document.body) element.focus({ preventScroll: true })
  }, [viewReady])

  useEffect(() => {
    if (!expired && !changed) return
    let active = true
    void (async () => {
      await purgePrivateData(client)
      if (!active) return
      if (expired) {
        client.removeQueries({ queryKey: sessionQuery.queryKey })
        await router.navigate({ to: "/login", search: { result: "expired" }, replace: true })
      }
      if (active || expired) await router.invalidate()
    })()
    return () => { active = false }
  }, [changed, client, expired, router])

  useEffect(() => () => logoutRequest.current?.abort(), [])

  async function logout() {
    if (logoutRequest.current) return
    const controller = new AbortController()
    logoutRequest.current = controller
    setSigningOut(true)
    document.documentElement.dataset.sessionFrozen = "true"
    setLogoutError(null)
    await client.cancelQueries({ queryKey: sessionQuery.queryKey })
    await purgePrivateData(client)
    try {
      await endSession(controller.signal)
    } catch (error) {
      if (controller.signal.aborted) return
      if (!isExpired(error)) {
        logoutRequest.current = null
        setSigningOut(false)
        setLogoutError(error)
        recheck()
        return
      }
    }
    channel.current?.postMessage("session-changed")
    client.removeQueries({ queryKey: sessionQuery.queryKey })
    await router.navigate({ to: "/login", replace: true })
    await router.invalidate()
  }

  if (signingOut) return <SessionLoading message="Disconnessione…" />
  if (expired || changed || query.isPending) return <SessionLoading />
  // During a check or a service failure the view stays mounted but hidden, so open forms keep their content.
  const hidden = query.isFetching || query.isError
  return (
    <>
      {hidden && (
        <div className="fixed inset-0 z-50 overflow-auto bg-background">
          {query.isFetching ? <SessionLoading /> : <SessionError error={query.error} retry={recheck} />}
        </div>
      )}
      <div data-private className={hidden ? "invisible" : undefined}>
        <header className="border-b border-border bg-card">
          <div className="mx-auto flex min-h-17 max-w-6xl flex-wrap items-center justify-between gap-x-8 gap-y-1 px-6 py-3 md:px-10">
            <Brand />
            <MainNav />
            <Button type="button" variant="outline" className="h-10 px-3" onClick={() => void logout()}>
              <LogOut aria-hidden="true" />
              Esci
            </Button>
          </div>
        </header>
        {logoutError !== null && (
          <p role="alert" className="mx-auto mt-5 max-w-6xl px-6 text-sm text-destructive md:px-10">
            Impossibile completare la disconnessione. Riprova.
          </p>
        )}
        <Outlet key={scope} />
      </div>
    </>
  )
}
