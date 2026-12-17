import { afterEach, describe, expect, it, vi } from "vitest"
import { HTTPError, InvalidResponseError, NetworkError, readSession } from "./http"

afterEach(() => vi.unstubAllGlobals())

const signal = () => new AbortController().signal
const session = { scope: "a".repeat(43), expiresAt: "2099-12-01T10:00:00Z" }

describe("session HTTP client", () => {
  it("uses the same-origin endpoint and validates a session response", async () => {
    const fetch = vi.fn(() => Promise.resolve(Response.json(session)))
    vi.stubGlobal("fetch", fetch)
    await expect(readSession(signal())).resolves.toEqual(session)
    expect(fetch).toHaveBeenCalledWith(expect.objectContaining({
      url: window.location.origin + "/api/auth/session", credentials: "same-origin", cache: "no-store",
    }))
  })

  it("preserves the server status and safe problem details", async () => {
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(Response.json({
      type: "about:blank", title: "Unauthorized", status: 401, code: "session_required", requestId: "test-id",
    }, { status: 401, headers: { "content-type": "application/problem+json" } }))))
    const failure = readSession(signal())
    await expect(failure).rejects.toBeInstanceOf(HTTPError)
    await expect(failure).rejects.toMatchObject({ status: 401, code: "session_required", requestId: "test-id" })
  })

  it("distinguishes malformed session data and network failure", async () => {
    const fetch = vi.fn()
      .mockResolvedValueOnce(Response.json({ ...session, expiresAt: "yesterday" }))
      .mockResolvedValueOnce(new Response("{", { headers: { "content-type": "application/json" } }))
      .mockRejectedValueOnce(new TypeError("fetch failed"))
    vi.stubGlobal("fetch", fetch)
    await expect(readSession(signal())).rejects.toBeInstanceOf(InvalidResponseError)
    await expect(readSession(signal())).rejects.toBeInstanceOf(InvalidResponseError)
    await expect(readSession(signal())).rejects.toBeInstanceOf(NetworkError)
  })

  it("propagates cancellation and discards a late response", async () => {
    let finish: (value: Response) => void = () => { throw new Error("Request has not started") }
    const fetch = vi.fn(() => new Promise<Response>((resolve) => { finish = resolve }))
    vi.stubGlobal("fetch", fetch)
    const controller = new AbortController()
    const result = readSession(controller.signal)
    await vi.waitFor(() => expect(fetch).toHaveBeenCalledOnce())
    controller.abort()
    finish(Response.json(session))
    await expect(result).rejects.toMatchObject({ name: "AbortError" })
  })
})
