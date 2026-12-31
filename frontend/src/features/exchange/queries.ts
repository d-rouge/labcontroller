import { queryOptions } from "@tanstack/react-query"
import {
  addExchangeKey, createExchangeAccount, deleteExchangeAccount, deleteExchangeKey, listExchangeAccounts,
} from "@/api/generated/sdk.gen"
import { zExchangeAccount, zExchangeAccountList, zExchangeKey } from "@/api/generated/zod.gen"
import { request, requestEmpty } from "@/api/http"
import type { newAccountValues, newKeyValues } from "./model"

export const exchangeAccountsQuery = (scope: string) => queryOptions({
  queryKey: ["exchange-accounts", scope],
  queryFn: ({ signal }) => request(listExchangeAccounts({ signal }), zExchangeAccountList, signal),
  meta: { sessionScope: scope },
  retry: false,
})

export function saveAccount({ name, address }: typeof newAccountValues, signal: AbortSignal) {
  const body = { name: name.trim(), venue: "hyperliquid", network: "testnet", address: address.trim() } as const
  return request(createExchangeAccount({ body, signal }), zExchangeAccount, signal)
}

export function saveKey(exchangeAccountId: string, { label, secret }: typeof newKeyValues, signal: AbortSignal) {
  return request(addExchangeKey({ path: { exchangeAccountId }, body: { label: label.trim(), secret: secret.trim() }, signal }), zExchangeKey, signal)
}

export const removeAccount = (exchangeAccountId: string, signal: AbortSignal) =>
  requestEmpty(deleteExchangeAccount({ path: { exchangeAccountId }, signal }), signal)

export const removeKey = (exchangeAccountId: string, exchangeKeyId: string, signal: AbortSignal) =>
  requestEmpty(deleteExchangeKey({ path: { exchangeAccountId, exchangeKeyId }, signal }), signal)
