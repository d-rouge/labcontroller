import { execFileSync } from "node:child_process"
import AxeBuilder from "@axe-core/playwright"
import { expect, test, type Page } from "@playwright/test"

const dashboard = (page: Page) => page.getByRole("heading", { name: "Dashboard", exact: true })
const loginButton = (page: Page) => page.getByRole("button", { name: "Accedi", exact: true })
const usernameField = (page: Page) => page.getByRole("textbox", { name: "Nome utente" })
const passwordField = (page: Page) => page.getByLabel("Password", { exact: true })

function fixturePassword() {
  const password = process.env.BROWSER_TEST_PASSWORD
  if (!password) throw new Error("BROWSER_TEST_PASSWORD must be set by the browser test fixture")
  return password
}

async function signIn(page: Page, username = "operator") {
  await usernameField(page).fill(username)
  await passwordField(page).fill(fixturePassword())
  await loginButton(page).click()
  await expect(dashboard(page)).toBeVisible()
}

async function checkAccessibility(page: Page) {
  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze()
  expect(result.violations.map(({ id, nodes }) => ({ id, targets: nodes.map(node => node.target) }))).toEqual([])
}

test("signs in by keyboard from a deep link and checks accessibility", async ({ page }) => {
  await page.goto("/dashboard")
  await expect(page).toHaveURL(/\/login$/)
  await expect(loginButton(page)).toBeVisible()
  await checkAccessibility(page)
  await page.keyboard.press("Tab")
  await expect(usernameField(page)).toBeFocused()
  await page.keyboard.insertText("operator")
  await page.keyboard.press("Tab")
  await expect(passwordField(page)).toBeFocused()
  await page.keyboard.insertText(fixturePassword())
  await page.keyboard.press("Enter")
  await expect(dashboard(page)).toBeVisible()
  await checkAccessibility(page)
  await page.reload()
  await expect(dashboard(page)).toBeVisible()
})

test("revokes login and hides protected content when navigating Back", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.goto("/login")
  await page.goto("/dashboard")
  await expect(dashboard(page)).toBeVisible()
  await page.getByRole("button", { name: "Esci" }).click()
  await expect(loginButton(page)).toBeVisible()
  expect((await page.request.get("/api/auth/session")).status()).toBe(401)
  await page.goBack()
  await expect(loginButton(page)).toBeVisible()
  const sessionCheck = page.waitForRequest("**/api/auth/session")
  await page.goBack()
  await sessionCheck
  await expect(loginButton(page)).toBeVisible()
  await expect(dashboard(page)).toHaveCount(0)
})

test("expires a session after the browser revalidates it", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  const testDatabase = process.env.BROWSER_TEST_DB
  if (!testDatabase) throw new Error("BROWSER_TEST_DB must point to the browser database fixture")
  execFileSync(testDatabase, ["expire"], { stdio: "ignore" })
  await page.evaluate(() => window.dispatchEvent(new Event("focus")))
  await expect(page.getByRole("alert")).toHaveText("La sessione è scaduta. Accedi di nuovo per continuare.")
  await expect(dashboard(page)).toHaveCount(0)
})

test("hides the old view while rechecking an identity change", async ({ page, context }) => {
  await page.goto("/login")
  await signIn(page)
  const first = await (await page.request.get("/api/auth/session")).json()
  const second = await context.newPage()
  await second.goto("/login")

  let release: () => void = () => {}
  const hold = new Promise<void>((resolve) => { release = resolve })
  await page.route("**/api/auth/session", async (route) => {
    await hold
    await route.continue()
  })
  try {
    await signIn(second, "analyst")
    const current = await (await second.request.get("/api/auth/session")).json()
    expect(current.scope).not.toBe(first.scope)
    await expect(page.getByRole("status")).toHaveText("Verifica della sessione…")
    await expect(dashboard(page)).toHaveCount(0)
  } finally {
    release()
  }
  await expect(dashboard(page)).toBeVisible()
})

test("shows invalid credentials on a narrow screen and allows recovery", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await usernameField(page).fill("operator")
  await passwordField(page).fill("incorrect")
  await loginButton(page).click()
  await expect(page.getByRole("alert")).toHaveText("Nome utente o password non validi.")
  await expect(loginButton(page)).toBeEnabled()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await signIn(page)
})
