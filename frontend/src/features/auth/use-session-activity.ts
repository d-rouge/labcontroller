import { useQueryClient } from "@tanstack/react-query"
import { useCallback, useEffect, useRef } from "react"
import { isExpired, readSession } from "@/api/http"
import { sessionQuery } from "./session"

const interval = 60_000

/**
 * Returns a callback for user input. It extends the session at most once a minute, so writing for longer than
 * the idle limit does not end the session. It does not hide the page like a session check does.
 */
export function useSessionActivity() {
  const client = useQueryClient()
  const last = useRef(0)
  const request = useRef<AbortController>(null)
  useEffect(() => {
    last.current = Date.now()
    return () => request.current?.abort()
  }, [])
  return useCallback(() => {
    if (Date.now() - last.current < interval) return
    last.current = Date.now()
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    readSession(controller.signal).then(
      (session) => client.setQueryData(sessionQuery.queryKey, session),
      (error: unknown) => {
        // Other failures leave the session as it was. The next save reports them.
        if (isExpired(error)) void client.refetchQueries({ queryKey: sessionQuery.queryKey })
      },
    )
  }, [client])
}
