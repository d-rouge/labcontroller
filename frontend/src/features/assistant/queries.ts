import { queryOptions, skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import type { AssistantStatus } from "@/api/generated/types.gen"
import { askAssistant, getAssistant } from "@/api/generated/sdk.gen"
import { zAssistantAnswer, zAssistantStatus } from "@/api/generated/zod.gen"
import { request } from "@/api/http"
import { history, isPending, type Exchange } from "./model"

export const assistantQuery = (scope: string) => queryOptions({
  queryKey: ["assistant", scope],
  queryFn: ({ signal }) => request(getAssistant({ signal }), zAssistantStatus, signal),
  meta: { sessionScope: scope },
  retry: false,
})

const none: Exchange[] = []

// The conversation lives in memory: it survives a visit to another page, and the end of the session removes it.
const conversationQuery = (scope: string) => queryOptions<Exchange[]>({
  queryKey: ["assistant-conversation", scope],
  queryFn: skipToken,
  initialData: none,
  staleTime: Infinity,
  gcTime: Infinity,
  meta: { sessionScope: scope },
})

export function useConversation(scope: string) {
  const client = useQueryClient()
  const { data: exchanges = none } = useQuery(conversationQuery(scope))
  const key = conversationQuery(scope).queryKey
  // After the end of the session there is no conversation left, and a late answer must not create one.
  const settle = (id: string, outcome: Partial<Exchange>) => client.setQueryData(key, (current: Exchange[] | undefined) =>
    current?.map((exchange) => exchange.id === id ? { ...exchange, ...outcome } : exchange))

  // Leaving the page does not cancel the question, because it is already paid for.
  const { mutate } = useMutation({
    mutationFn: ({ question, earlier, includeJournal }: { id: string; question: string; earlier: Exchange[]; includeJournal: boolean }) => {
      const { signal } = new AbortController()
      return request(askAssistant({ body: { question, history: history(earlier), includeJournal }, signal }), zAssistantAnswer, signal)
    },
    meta: { sessionScope: scope },
    onSuccess: (answer, { id }) => {
      if (settle(id, { answer })) {
        client.setQueryData(assistantQuery(scope).queryKey, (status: AssistantStatus | undefined) =>
          status && { ...status, remainingQuestions: answer.remainingQuestions })
      }
    },
    onError: (error, { id }) => {
      if (settle(id, { error })) void client.invalidateQueries({ queryKey: assistantQuery(scope).queryKey })
    },
  })

  return {
    exchanges,
    pending: exchanges.some(isPending),
    ask: (question: string, includeJournal: boolean) => {
      const id = crypto.randomUUID()
      client.setQueryData(key, [...exchanges, { id, question }])
      mutate({ id, question, earlier: exchanges, includeJournal })
    },
    clear: () => client.setQueryData(key, []),
  }
}
