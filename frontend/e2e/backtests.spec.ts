import { expect, test, type Page } from "@playwright/test"
import { checkAccessibility, signIn } from "./support"

const title = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true })
const field = (page: Page, name: string) => page.getByRole("textbox", { name })
const status = (page: Page) => page.getByRole("region", { name: "Stato" }).getByRole("status")

async function launch(page: Page, name: string, market = "BTC") {
  await page.goto("/backtests/new")
  await field(page, "Nome").fill(name)
  await page.getByRole("combobox", { name: "Mercato" }).fill(market)
  await page.getByRole("button", { name: "Avvia backtest" }).click()
  await expect(title(page, name)).toBeVisible()
}

test("runs a backtest by keyboard and turns it into a bot", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.getByRole("navigation").getByRole("link", { name: "Backtest" }).click()
  await expect(title(page, "Backtest")).toBeFocused()
  await checkAccessibility(page)
  await page.keyboard.press("Tab")
  await page.keyboard.press("Enter")
  await expect(title(page, "Nuovo backtest")).toBeFocused()
  await page.keyboard.press("Tab")
  await page.keyboard.insertText("Trend storico")
  await page.keyboard.press("Enter")
  await expect(page.getByRole("combobox", { name: "Mercato" })).toBeFocused()
  await checkAccessibility(page)
  await page.keyboard.insertText("btc")
  await page.keyboard.press("Enter")

  await expect(title(page, "Trend storico")).toBeFocused()
  await expect(page.getByRole("progressbar", { name: "Avanzamento" })).toBeVisible()
  await checkAccessibility(page)
  await expect(status(page)).toHaveText("Completato")
  await expect(page.getByText("+1,19% sul capitale")).toBeVisible()
  const chart = page.getByRole("slider", { name: "Capitale simulato nel tempo" })
  await chart.focus()
  await page.keyboard.press("Home")
  await expect(chart).toHaveAttribute("aria-valuetext", /1\.000,00/)
  await expect(page.getByRole("region", { name: "Operazioni simulate" }).getByRole("row")).toHaveCount(3)
  await page.getByText("Come è stato simulato").click()
  await checkAccessibility(page)

  await page.getByRole("link", { name: "Crea un bot paper" }).click()
  await expect(field(page, "Nome")).toHaveValue("Trend storico")
  await page.getByRole("button", { name: "Crea bot" }).click()
  await page.getByRole("link", { name: "Prova questa configurazione" }).click()
  await expect(field(page, "Nome")).toHaveValue("Trend storico")
})

test("cancels a backtest and explains a failed one", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.goto("/backtests/new")
  await field(page, "Nome").fill("Senza fine")
  await page.getByRole("combobox", { name: "Mercato" }).fill("BTC")
  await page.getByRole("combobox", { name: "Tipo" }).selectOption("regimeRouter")
  await expect(field(page, "Media veloce")).toHaveCount(0)
  await checkAccessibility(page)
  await page.getByRole("button", { name: "Avvia backtest" }).click()
  await expect(status(page)).toHaveText("In corso")
  await expect(page.getByText("nessun bot, paper o live, può eseguirla")).toBeVisible()
  await expect(page.getByRole("link", { name: "Crea un bot paper" })).toHaveCount(0)
  await page.getByRole("button", { name: "Annulla backtest" }).click()
  await expect(status(page)).toHaveText("Annullato")

  await launch(page, "Senza dati", "ETH")
  await expect(status(page)).toHaveText("Non riuscito")
  await expect(page.getByText("Prova con un periodo più recente")).toBeVisible()
  await checkAccessibility(page)
})

test("compares two backtests and shows what changes", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await launch(page, "Leva uno")
  await expect(status(page)).toHaveText("Completato")
  await page.getByRole("link", { name: "Ripeti con modifiche" }).click()
  await field(page, "Nome").fill("Leva tre")
  await field(page, "Leva").fill("3")
  await page.getByRole("button", { name: "Avvia backtest" }).click()
  await expect(status(page)).toHaveText("Completato")

  await page.goto("/backtests")
  await page.getByRole("checkbox", { name: "Seleziona Leva uno per il confronto" }).first().check()
  await page.getByRole("checkbox", { name: "Seleziona Leva tre per il confronto" }).first().check()
  await checkAccessibility(page)
  await page.getByRole("link", { name: "Confronta" }).click()
  await expect(title(page, "Confronto")).toBeFocused()
  const table = page.getByRole("region", { name: "Tabella del confronto" })
  await expect(table.getByRole("row", { name: /^Leva/ })).toContainText("3×")
  await expect(table.getByRole("row", { name: /^Media veloce/ })).toHaveCount(0)
  await expect(page.getByRole("slider")).toHaveCount(2)
  await checkAccessibility(page)

  await page.setViewportSize({ width: 360, height: 780 })
  for (const target of [page.url(), "/backtests", "/backtests/new"]) {
    await page.goto(target)
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
    await checkAccessibility(page)
  }
})

test("says when the controller does not answer", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.route("**/api/backtests*", (route) => route.fulfill({
    status: 503, contentType: "application/problem+json", body: JSON.stringify({
      type: "about:blank", title: "Service Unavailable", status: 503, code: "controller_unavailable", requestId: "test",
    }),
  }))
  await page.goto("/backtests")
  await expect(page.getByRole("alert")).toContainText("Il controller non risponde")
  await page.goto("/backtests/new")
  await field(page, "Nome").fill("Prova")
  await page.getByRole("combobox", { name: "Mercato" }).fill("BTC")
  await page.getByRole("button", { name: "Avvia backtest" }).click()
  await expect(page.getByRole("alert")).toContainText("potrebbe essere già in coda")
})
