import { queryOptions, type QueryClient } from "@tanstack/react-query"
import { readSession } from "@/api/http"

export const sessionQuery = queryOptions({
  queryKey: ["session"],
  queryFn: ({ signal }) => readSession(signal),
  staleTime: 0,
  gcTime: 30_000,
  retry: false,
  refetchOnMount: false,
  refetchOnWindowFocus: false,
  refetchOnReconnect: false,
})

export async function purgePrivateData(client: QueryClient) {
  const match = { predicate: (entry: { meta?: Record<string, unknown> }) => typeof entry.meta?.sessionScope === "string" }
  await client.cancelQueries(match)
  client.removeQueries(match)
  const mutations = client.getMutationCache()
  for (const mutation of mutations.findAll(match)) {
    mutations.remove(mutation)
  }
}

export async function checkSession(client: QueryClient) {
  const previous = client.getQueryData(sessionQuery.queryKey)
  try {
    const current = await client.fetchQuery(sessionQuery)
    if (previous && previous.scope !== current.scope) {
      await purgePrivateData(client)
    }
    return current
  } catch (error) {
    await purgePrivateData(client)
    throw error
  }
}
