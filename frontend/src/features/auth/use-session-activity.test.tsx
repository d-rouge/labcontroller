import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { cleanup, renderHook } from "@testing-library/react"
import { afterEach, beforeEach, expect, it, vi } from "vitest"
import { sessionQuery } from "./session"
import { useSessionActivity } from "./use-session-activity"

const session = { scope: "a".repeat(43), expiresAt: "2099-12-01T10:00:00Z" }

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => {
  cleanup()
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

function setup(respond: () => Response) {
  const fetch = vi.fn(() => Promise.resolve(respond()))
  vi.stubGlobal("fetch", fetch)
  const client = new QueryClient()
  const { result, unmount } = renderHook(() => useSessionActivity(), {
    wrapper: ({ children }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>,
  })
  return { fetch, client, unmount, type: () => result.current() }
}

it("extends the session at most once a minute while the user types", async () => {
  const { fetch, client, type } = setup(() => Response.json(session))
  type()
  await vi.advanceTimersByTimeAsync(10)
  expect(fetch).not.toHaveBeenCalled()
  vi.advanceTimersByTime(60_000)
  type()
  type()
  await vi.waitFor(() => expect(client.getQueryData(sessionQuery.queryKey)).toEqual(session))
  expect(fetch).toHaveBeenCalledOnce()
})

it("ignores an answer that arrives after the form is gone", async () => {
  const { fetch, client, type, unmount } = setup(() => Response.json(session))
  vi.advanceTimersByTime(60_000)
  type()
  unmount()
  await vi.advanceTimersByTimeAsync(10)
  expect(fetch).toHaveBeenCalledOnce()
  expect(client.getQueryData(sessionQuery.queryKey)).toBeUndefined()
})
