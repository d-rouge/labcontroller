import { expect, test, type Page } from "@playwright/test"
import { checkAccessibility, signIn } from "./support"

const title = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true })

async function startBot(page: Page, name: string) {
  await page.goto("/bots/new")
  await page.getByRole("textbox", { name: "Nome" }).fill(name)
  await page.getByRole("combobox", { name: "Mercato" }).fill("BTC")
  await page.getByRole("textbox", { name: "Capitale simulato" }).fill("1000")
  await page.getByRole("button", { name: "Crea bot" }).click()
  await page.getByRole("button", { name: "Avvia" }).click()
  await expect(page.getByRole("region", { name: "Stato" }).getByRole("status")).toHaveText("In funzione")
}

test("shows the portfolio and analyses a bot by keyboard", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await startBot(page, "Bot in portafoglio")
  await page.getByRole("navigation").getByRole("link", { name: "Portafoglio" }).click()
  await expect(title(page, "Portafoglio")).toBeFocused()
  const paper = page.getByRole("region", { name: "Paper" })
  const row = paper.getByRole("region", { name: "Capitale per bot" }).getByRole("row", { name: /Bot in portafoglio/ })
  await expect(row).toContainText("In funzione")
  await expect(row).toContainText("+14,30")
  await expect(page.getByRole("region", { name: "Live" })).toContainText("Non puoi ancora avviare bot live")
  await checkAccessibility(page)

  await row.getByRole("link").click()
  await page.getByRole("link", { name: "Analisi di questo bot" }).click()
  await expect(title(page, "Analisi")).toBeFocused()
  await expect(page.getByRole("combobox", { name: "Bot" })).toHaveValue(/^[0-9a-f]{32}$/)
  await expect(page.getByText("da 2 operazioni, paper")).toBeVisible()
  await checkAccessibility(page)

  const chart = page.getByRole("slider", { name: "Risultato cumulato per giorno" })
  await chart.focus()
  await expect(chart).toHaveAttribute("aria-valuetext", /11,90/)
  await page.keyboard.press("ArrowLeft")
  await expect(chart).toHaveAttribute("aria-valuetext", /15,10/)
  await page.getByText("Valori per giorno").click()
  await expect(page.getByRole("region", { name: "Valori per giorno" }).getByRole("row")).toHaveCount(3)

  await page.getByRole("combobox", { name: "Periodo" }).selectOption("7d")
  await expect(page.getByRole("status")).toHaveText("Nessuna operazione chiusa in questo periodo.")
  await expect(page).toHaveURL(/period=7d/)
})

test("shows no old amounts while the controller does not answer", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.route(/\/api\/(portfolio|analysis)/, (route) => route.fulfill({
    status: 503, contentType: "application/problem+json", body: JSON.stringify({
      type: "about:blank", title: "Service Unavailable", status: 503, code: "controller_unavailable", requestId: "test",
    }),
  }))
  for (const target of ["/portfolio", "/analysis"]) {
    await page.goto(target)
    await expect(page.getByRole("alert")).toContainText("i valori attuali non sono noti")
    await expect(page.getByRole("table")).toHaveCount(0)
  }
})

test("fits the portfolio pages on a narrow screen", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await signIn(page)
  await startBot(page, "NomeMoltoLungoSenzaSpaziPerControllareLaLarghezzaDelPortafoglio")
  for (const target of ["/portfolio", "/analysis?period=all"]) {
    await page.goto(target)
    await expect(page.getByRole("table").first()).toBeVisible()
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
    await checkAccessibility(page)
  }
})
