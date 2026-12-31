import { MutationCache, QueryCache, QueryClient, queryOptions } from "@tanstack/react-query"
import { isExpired, readSession } from "@/api/http"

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

/** Rechecks the session when a private request returns 401, so the protected layout can end it. */
export function createQueryClient() {
  const recheck = (error: unknown, scope: unknown) => {
    if (typeof scope === "string" && isExpired(error)) void client.refetchQueries({ queryKey: sessionQuery.queryKey })
  }
  const client = new QueryClient({
    defaultOptions: { mutations: { retry: false } },
    queryCache: new QueryCache({ onError: (error, query) => recheck(error, query.meta?.sessionScope) }),
    mutationCache: new MutationCache({
      onError: (error, _variables, _result, mutation) => recheck(error, mutation.meta?.sessionScope),
    }),
  })
  return client
}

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
