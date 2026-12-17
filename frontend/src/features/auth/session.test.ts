import { CancelledError, QueryClient } from "@tanstack/react-query"
import { expect, it, vi } from "vitest"
import { purgePrivateData } from "./session"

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
