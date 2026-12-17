import { client } from "./generated/client.gen"
import { getSession, login, logout } from "./generated/sdk.gen"
import { zProblem, zSession } from "./generated/zod.gen"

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

export async function readSession(signal: AbortSignal) {
  let result: Awaited<ReturnType<typeof getSession>>
  try {
    result = await getSession({ signal })
  } catch (error) {
    signal.throwIfAborted()
    if (error instanceof SyntaxError) {
      throw new InvalidResponseError()
    }
    throw new NetworkError(error)
  }
  signal.throwIfAborted()
  const response = checkedResponse(result.response, result.error)
  const session = zSession.safeParse(result.data)
  if (response.status !== 200 || !response.headers.get("content-type")?.startsWith("application/json") ||
      !session.success || Date.parse(session.data.expiresAt) <= Date.now()) {
    throw new InvalidResponseError()
  }
  return session.data
}

export async function startSession(credentials: LoginCredentialsWritable, signal: AbortSignal) {
  let result: Awaited<ReturnType<typeof login>>
  try {
    result = await login({ body: credentials, signal })
  } catch (error) {
    signal.throwIfAborted()
    throw new NetworkError(error)
  }
  signal.throwIfAborted()
  if (checkedResponse(result.response, result.error).status !== 204) {
    throw new InvalidResponseError()
  }
}

export async function endSession(signal: AbortSignal) {
  let result: Awaited<ReturnType<typeof logout>>
  try {
    result = await logout({ signal })
  } catch (error) {
    signal.throwIfAborted()
    throw new NetworkError(error)
  }
  signal.throwIfAborted()
  if (checkedResponse(result.response, result.error).status !== 204) {
    throw new InvalidResponseError()
  }
}
