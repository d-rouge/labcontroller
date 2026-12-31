import { expect, test, type Page } from "@playwright/test"
import { checkAccessibility, signIn } from "./support"

const title = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true })
const field = (page: Page, name: string) => page.getByRole("textbox", { name })

async function createBot(page: Page, name: string) {
  await page.goto("/bots/new")
  await field(page, "Nome").fill(name)
  await page.getByRole("combobox", { name: "Mercato" }).fill("btc")
  await field(page, "Capitale simulato").fill("1500,50")
  await page.getByRole("button", { name: "Crea bot" }).click()
  await expect(title(page, name)).toBeVisible()
}

test("creates a bot by keyboard and changes its risk limits", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.getByRole("navigation").getByRole("link", { name: "Bot" }).click()
  await expect(title(page, "Bot")).toBeFocused()
  await checkAccessibility(page)
  await page.keyboard.press("Tab")
  await expect(page.getByRole("link", { name: "Nuovo bot" })).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(title(page, "Nuovo bot")).toBeFocused()

  await page.keyboard.press("Tab")
  await expect(field(page, "Nome")).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(field(page, "Nome")).toBeFocused()
  await expect(field(page, "Nome")).toHaveAttribute("aria-invalid", "true")
  await checkAccessibility(page)
  await page.keyboard.insertText("Trend da tastiera")
  await page.keyboard.press("Tab")
  await expect(page.getByRole("combobox", { name: "Modalità" })).toBeFocused()
  await page.keyboard.press("Tab")
  await page.keyboard.insertText("btc")
  await page.keyboard.press("Enter")

  await expect(title(page, "Trend da tastiera")).toBeFocused()
  await expect(page.getByText("BTC", { exact: true })).toBeVisible()
  await checkAccessibility(page)

  await page.getByRole("link", { name: "Modifica" }).click()
  await field(page, "Rischio per operazione").fill("3")
  await field(page, "Perdita massima giornaliera").fill("1")
  await page.getByRole("button", { name: "Salva modifiche" }).click()
  await expect(page.locator("[aria-invalid=true]")).toBeFocused()
  await field(page, "Rischio per operazione").fill("0,75")
  await field(page, "Leva").fill("51")
  await page.getByRole("button", { name: "Salva modifiche" }).click()
  await expect(field(page, "Leva")).toHaveAccessibleDescription(/al massimo 50/)
  await expect(field(page, "Leva")).toBeFocused()
  await field(page, "Leva").fill("50")
  await page.getByRole("button", { name: "Salva modifiche" }).click()
  await expect(page.getByText("0,75%")).toBeVisible()
  const botId = new URL(page.url()).pathname.split("/").pop()
  await page.getByRole("link", { name: "Note del journal su questo bot" }).click()
  await expect(page).toHaveURL(new RegExp(`/journal\\?botId=${botId}$`))
  await expect(title(page, "Journal")).toBeVisible()
})

test("keeps unsaved changes across a session check and refuses to overwrite a newer version", async ({ page, context }) => {
  await page.goto("/login")
  await signIn(page)
  await createBot(page, "Prima versione")
  await page.getByRole("link", { name: "Modifica" }).click()
  await field(page, "Nome").fill("Modifica locale")
  const sessionCheck = page.waitForResponse("**/api/auth/session")
  await page.evaluate(() => window.dispatchEvent(new Event("focus")))
  await sessionCheck
  await expect(field(page, "Nome")).toHaveValue("Modifica locale")

  const other = await context.newPage()
  await other.goto(page.url())
  await field(other, "Nome").fill("Seconda versione")
  await other.getByRole("button", { name: "Salva modifiche" }).click()
  await expect(title(other, "Seconda versione")).toBeVisible()

  await page.getByRole("button", { name: "Salva modifiche" }).click()
  await expect(page.getByRole("alert")).toContainText("Il bot è cambiato")
  await expect(field(page, "Nome")).toHaveValue("Modifica locale")
  await page.getByRole("button", { name: "Scarta le mie modifiche" }).click()
  await expect(field(page, "Nome")).toHaveValue("Seconda versione")
})

test("does not show a bot to another user", async ({ page, browser }) => {
  await page.goto("/login")
  await signIn(page)
  await createBot(page, "Bot riservato")
  const context = await browser.newContext()
  try {
    const other = await context.newPage()
    await other.goto(new URL("/login", page.url()).href)
    await signIn(other, "analyst")
    await other.goto(page.url())
    await expect(other.getByRole("alert")).toHaveText("Questo bot non esiste o appartiene a un altro utente.")
    await other.getByRole("link", { name: "Vai ai tuoi bot" }).click()
    await expect(other.getByText("Non hai ancora creato nessun bot.")).toBeVisible()
  } finally {
    await context.close()
  }
})

test("warns that a bot may exist when creation is not confirmed", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await page.route("**/api/bots", (route) => route.request().method() === "POST" ? route.abort() : route.continue())
  await page.goto("/bots/new")
  await field(page, "Nome").fill("Incerto")
  await page.getByRole("combobox", { name: "Mercato" }).fill("ETH")
  await page.getByRole("button", { name: "Crea bot" }).click()
  await expect(page.getByRole("alert")).toContainText("potrebbe essere già stato creato")
  await expect(field(page, "Nome")).toHaveValue("Incerto")
})

test("starts, pauses and stops a bot by keyboard, then opens a trade", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await createBot(page, "Ciclo completo")
  const state = page.getByRole("region", { name: "Stato" })
  const press = async (name: string) => {
    await state.getByRole("button", { name }).focus()
    await page.keyboard.press("Enter")
  }
  await expect(state.getByRole("status")).toHaveText("Mai avviato")
  await expect(page.getByRole("heading", { name: "Risultati" })).toHaveCount(0)
  await press("Avvia")
  await expect(state.getByRole("status")).toHaveText("In funzione")
  await expect(state.getByRole("status")).toBeFocused()
  await expect(page.getByText("1.014,30")).toBeVisible()
  await checkAccessibility(page)

  await press("Pausa")
  await expect(state.getByRole("status")).toContainText("In pausa")
  await press("Riprendi")
  await expect(state.getByRole("status")).toHaveText("In funzione")

  // An open position needs a confirmation.
  await press("Spegni")
  await expect(state.getByRole("group")).toContainText("posizione simulata aperta")
  await page.keyboard.press("Tab")
  await page.keyboard.press("Enter")
  await expect(state.getByRole("status")).toHaveText("Fermo")
  await expect(state.getByRole("button", { name: "Avvia" })).toBeVisible()

  await page.getByRole("row", { name: /Obiettivo/ }).getByRole("link").click()
  await expect(page).toHaveURL(/\/trades\/BTC:1000:long$/)
  await expect(title(page, "Operazione 1")).toBeFocused()
  await checkAccessibility(page)
  await page.reload()
  await expect(title(page, "Operazione 1")).toBeVisible()
  await page.getByRole("link", { name: "Note del journal su questa operazione" }).click()
  await expect(page).toHaveURL(/tradeId=/)

  await page.goto("/bots")
  await expect(page.getByRole("listitem").filter({ hasText: "Ciclo completo" })).toContainText("Fermo")
})

test("shows a bot as unreachable while the controller does not answer", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await createBot(page, "Senza controller")
  const state = page.getByRole("region", { name: "Stato" })
  await state.getByRole("button", { name: "Avvia" }).click()
  await expect(state.getByRole("status")).toHaveText("In funzione")
  const down = { status: 503, contentType: "application/problem+json", body: JSON.stringify({
    type: "about:blank", title: "Service Unavailable", status: 503, code: "controller_unavailable", requestId: "test",
  }) }
  await page.route(/\/api\/(bot-runs|bots\/\w+\/(run|pause))$/, (route) => route.fulfill(down))
  await state.getByRole("button", { name: "Pausa" }).click()
  await expect(state.getByRole("alert")).toContainText("non è stato confermato")
  await expect(state.getByRole("status")).toContainText("Irraggiungibile")
  await expect(state.getByRole("button")).toHaveCount(0)
  await checkAccessibility(page)
  await page.goto("/bots")
  await expect(page.getByRole("listitem").filter({ hasText: "Senza controller" })).toContainText("Irraggiungibile")
  await page.unroute(/\/api\/(bot-runs|bots\/\w+\/(run|pause))$/)
  await page.getByRole("link", { name: "Senza controller" }).click()
  await expect(state.getByRole("status")).toHaveText("In funzione")
})

test("fits the bot pages on a narrow screen", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await signIn(page)
  await createBot(page, "NomeMoltoLungoSenzaSpaziPerControllareLaLarghezzaDellaPagina")
  await page.getByRole("button", { name: "Avvia" }).click()
  await expect(page.getByRole("table")).toBeVisible()
  const botURL = page.url()
  for (const url of [botURL, `${botURL}/edit`, `${botURL}/trades/BTC:2000:short`, "/bots"]) {
    await page.goto(url)
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible()
    await expect(page.getByText("Caricamento…")).toHaveCount(0)
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
    await checkAccessibility(page)
  }
})
