import AxeBuilder from "@axe-core/playwright"
import { expect, type Page } from "@playwright/test"

export const dashboard = (page: Page) => page.getByRole("heading", { name: "Dashboard", exact: true })
export const loginButton = (page: Page) => page.getByRole("button", { name: "Accedi", exact: true })
export const usernameField = (page: Page) => page.getByRole("textbox", { name: "Nome utente" })
export const passwordField = (page: Page) => page.getByLabel("Password", { exact: true })

export function fixturePassword() {
  const password = process.env.BROWSER_TEST_PASSWORD
  if (!password) throw new Error("BROWSER_TEST_PASSWORD must be set by the browser test fixture")
  return password
}

export async function signIn(page: Page, username = "operator") {
  await usernameField(page).fill(username)
  await passwordField(page).fill(fixturePassword())
  await loginButton(page).click()
  await expect(dashboard(page)).toBeVisible()
}

export async function checkAccessibility(page: Page) {
  // A control that fades from disabled to enabled has too little contrast until the transition ends.
  await page.evaluate(() => Promise.allSettled(
    document.getAnimations().filter((animation) => animation instanceof CSSTransition).map((animation) => animation.finished),
  ))
  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze()
  expect(result.violations.map(({ id, nodes }) => ({ id, targets: nodes.map(node => node.target) }))).toEqual([])
}
