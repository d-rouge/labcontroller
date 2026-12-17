import "@testing-library/jest-dom/vitest"
import { cleanup, render, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, it, vi } from "vitest"
import { LoginScreen } from "./login-screen"

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

it("submits username and password using the keyboard", async () => {
  const fetch = vi.fn<(request: Request) => Promise<Response>>(() => Promise.resolve(new Response(null, { status: 204 })))
  vi.stubGlobal("fetch", fetch)
  const onAuthenticated = vi.fn()
  render(<LoginScreen onAuthenticated={onAuthenticated} />)
  const user = userEvent.setup()

  await user.tab()
  expect(screen.getByRole("textbox", { name: "Nome utente" })).toHaveFocus()
  await user.keyboard("operator")
  await user.tab()
  expect(screen.getByLabelText("Password")).toHaveFocus()
  await user.keyboard("fixture-password")
  await user.keyboard("{Enter}")

  await waitFor(() => expect(onAuthenticated).toHaveBeenCalledOnce())
  const request = fetch.mock.calls[0]?.[0]
  expect(request?.url).toBe(window.location.origin + "/api/auth/login")
  expect(request?.method).toBe("POST")
  await expect(request?.json()).resolves.toEqual({ username: "operator", password: "fixture-password" })
})

it("shows a generic credentials error and allows another attempt", async () => {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(Response.json({
    type: "about:blank", title: "Unauthorized", status: 401, code: "invalid_credentials", requestId: "test",
  }, { status: 401 }))))
  const onAuthenticated = vi.fn()
  render(<LoginScreen onAuthenticated={onAuthenticated} />)
  const user = userEvent.setup()
  await user.type(screen.getByRole("textbox", { name: "Nome utente" }), "operator")
  await user.type(screen.getByLabelText("Password"), "incorrect")
  await user.click(screen.getByRole("button", { name: "Accedi" }))

  expect(await screen.findByRole("alert")).toHaveTextContent("Nome utente o password non validi.")
  expect(screen.getByRole("button", { name: "Accedi" })).toBeEnabled()
  expect(onAuthenticated).not.toHaveBeenCalled()
})
