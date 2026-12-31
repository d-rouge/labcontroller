import { CancelledError, QueryClient } from "@tanstack/react-query"
import { afterEach, expect, it, vi } from "vitest"
import { HTTPError } from "@/api/http"
import { createQueryClient, purgePrivateData, sessionQuery } from "./session"

afterEach(() => vi.unstubAllGlobals())

it("cancels outstanding private requests and removes old data and mutations", async () => {
  const client = new QueryClient()
  const key = ["test-resource", "old-session"]
  client.setQueryData(["public"], "available")
  let finish: (value: string) => void = () => { throw new Error("Request has not started") }
  const queryFn = vi.fn(({ signal }: { signal: AbortSignal }) => {
    expect(signal.aborted).toBe(false)
    return new Promise<string>((resolve) => { finish = resolve })
  })
  const pending = client.fetchQuery({ queryKey: key, queryFn, meta: { sessionScope: "old-session" } })
  const cancellation = expect(pending).rejects.toBeInstanceOf(CancelledError)
  client.getMutationCache().build(client, { meta: { sessionScope: "old-session" } })
  await purgePrivateData(client)
  await cancellation
  finish("late result")
  expect(client.getQueryState(key)).toBeUndefined()
  expect(client.getMutationCache().getAll()).toHaveLength(0)
  expect(client.getQueryData(["public"])).toBe("available")
  client.clear()
})

it("rechecks the session only when a private request finds it expired", async () => {
  const fetch = vi.fn(() => Promise.resolve(Response.json({ scope: "a".repeat(43), expiresAt: "2099-12-01T10:00:00Z" })))
  vi.stubGlobal("fetch", fetch)
  const client = createQueryClient()
  await client.fetchQuery(sessionQuery)
  const meta = { sessionScope: "current" }
  const fail = (status: number) => ({ retry: false, queryFn: () => Promise.reject(new HTTPError(status)) })

  await expect(client.fetchQuery({ queryKey: ["unavailable"], meta, ...fail(503) })).rejects.toBeInstanceOf(HTTPError)
  await expect(client.fetchQuery({ queryKey: ["public"], ...fail(401) })).rejects.toBeInstanceOf(HTTPError)
  expect(fetch).toHaveBeenCalledTimes(1)
  await expect(client.fetchQuery({ queryKey: ["expired"], meta, ...fail(401) })).rejects.toBeInstanceOf(HTTPError)
  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2))
  client.clear()
})
