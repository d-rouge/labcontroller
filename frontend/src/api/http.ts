import { client } from "./generated/client.gen"
import { getSession, login, logout } from "./generated/sdk.gen"
import { zProblem, zSession } from "./generated/zod.gen"

import type { z } from "zod"
import type { LoginCredentialsWritable } from "./generated/types.gen"

client.setConfig({
  baseUrl: window.location.origin,
  credentials: "same-origin",
  cache: "no-store",
  redirect: "error",
})

export class HTTPError extends Error {
  constructor(readonly status: number, readonly code?: string, readonly requestId?: string) {
    super("La richiesta è stata rifiutata dal server.")
  }
}

export class NetworkError extends Error {
  constructor(cause: unknown) {
    super("Impossibile raggiungere il server.", { cause })
  }
}

export class InvalidResponseError extends Error {
  constructor() {
    super("Risposta del server non valida.")
  }
}

export function isExpired(error: unknown) {
  return error instanceof HTTPError && error.status === 401
}

function checkedResponse(response: Response | undefined, error: unknown) {
  if (!response) {
    throw new NetworkError(error)
  }
  if (!response.ok) {
    const problem = zProblem.safeParse(error)
    throw new HTTPError(response.status, problem.data?.code, problem.data?.requestId)
  }
  return response
}

type Result = { data?: unknown; error?: unknown; response?: Response }

async function settled<T extends Result>(operation: Promise<T>, signal: AbortSignal) {
  let result: T
  try {
    result = await operation
  } catch (error) {
    signal.throwIfAborted()
    if (error instanceof SyntaxError) {
      throw new InvalidResponseError()
    }
    throw new NetworkError(error)
  }
  signal.throwIfAborted()
  return { response: checkedResponse(result.response, result.error), data: result.data }
}

/** Awaits a generated client call that returns JSON and validates its data against the generated schema. */
export async function request<T>(operation: Promise<Result>, schema: z.ZodType<T>, signal: AbortSignal) {
  const { response, data } = await settled(operation, signal)
  const parsed = schema.safeParse(data)
  if (!response.headers.get("content-type")?.startsWith("application/json") || !parsed.success) {
    throw new InvalidResponseError()
  }
  return parsed.data
}

/** Awaits a generated client call that succeeds with 204 and no content. */
export async function requestEmpty(operation: Promise<Result>, signal: AbortSignal) {
  const { response } = await settled(operation, signal)
  if (response.status !== 204) {
    throw new InvalidResponseError()
  }
}

export async function readSession(signal: AbortSignal) {
  const session = await request(getSession({ signal }), zSession, signal)
  if (Date.parse(session.expiresAt) <= Date.now()) {
    throw new InvalidResponseError()
  }
  return session
}

export function startSession(credentials: LoginCredentialsWritable, signal: AbortSignal) {
  return requestEmpty(login({ body: credentials, signal }), signal)
}

export function endSession(signal: AbortSignal) {
  return requestEmpty(logout({ signal }), signal)
}
