import { expect, test, type Page } from "@playwright/test"
import { checkAccessibility, signIn } from "./support"

const title = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true })
const question = (page: Page) => page.getByRole("textbox", { name: "Domanda" })

async function startBot(page: Page, name: string) {
  await page.goto("/bots/new")
  await page.getByRole("textbox", { name: "Nome" }).fill(name)
  await page.getByRole("combobox", { name: "Mercato" }).fill("BTC")
  await page.getByRole("textbox", { name: "Capitale simulato" }).fill("1000")
  await page.getByRole("button", { name: "Crea bot" }).click()
  await page.getByRole("button", { name: "Avvia" }).click()
  await expect(page.getByRole("region", { name: "Stato" }).getByRole("status")).toHaveText("In funzione")
}

async function saveKey(page: Page, provider: string) {
  await page.goto("/assistant/settings")
  await page.getByRole("combobox", { name: "Fornitore" }).selectOption(provider)
  await page.getByLabel("Chiave API").fill("fixture-assistant-key")
  await page.getByRole("button", { name: "Salva", exact: true }).click()
  await expect(question(page)).toBeVisible()
}

test("each user enters a key, which stays hidden and can be deleted", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await signIn(page)
  await page.goto("/assistant")
  await expect(page.getByRole("status")).toHaveText("L’assistente non è attivo.")
  await checkAccessibility(page)
  await page.getByRole("link", { name: "Configura l’assistente" }).click()
  await expect(title(page, "Impostazioni dell’assistente")).toBeFocused()

  await page.getByRole("combobox", { name: "Fornitore" }).selectOption("DeepSeek")
  await expect(page.getByRole("region", { name: "Dove vanno i tuoi dati" })).toContainText("in Cina")
  await expect(page.getByLabel("Modello")).toHaveValue(/^deepseek-/)
  await page.getByRole("button", { name: "Salva", exact: true }).click()
  await expect(page.getByLabel("Chiave API")).toBeFocused()
  await expect(page.getByLabel("Chiave API")).toHaveAccessibleDescription(/Inserisci la chiave API/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await checkAccessibility(page)
  await page.getByLabel("Chiave API").fill("fixture-assistant-key")
  await page.keyboard.press("Enter")
  await expect(page.getByText("vengono inviati a DeepSeek")).toBeVisible()

  await page.getByRole("link", { name: "Impostazioni" }).click()
  await expect(page.getByLabel("Chiave API")).toHaveValue("")
  await expect(page.getByLabel("Chiave API")).toHaveAccessibleDescription(/già salvata/)
  await page.getByLabel("Domande al giorno").fill("3")
  await page.getByRole("button", { name: "Salva", exact: true }).click()
  await expect(page.getByText("Restano 3 domande per oggi.")).toBeVisible()

  await page.getByRole("link", { name: "Impostazioni" }).click()
  await page.getByRole("button", { name: "Elimina chiave e spegni" }).click()
  await expect(page.getByRole("status")).toHaveText("L’assistente non è attivo.")
})

test("answers by keyboard and keeps the conversation while its sources are opened", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await saveKey(page, "OpenAI")
  await startBot(page, "Bot dell’assistente")
  await page.getByRole("navigation").getByRole("link", { name: "Assistente" }).click()
  await expect(title(page, "Assistente")).toBeFocused()
  await expect(page.getByText("vengono inviati a OpenAI")).toBeVisible()
  await expect(page.getByRole("checkbox")).not.toBeChecked()
  await checkAccessibility(page)

  await question(page).fill("Come vanno i miei bot?")
  await page.keyboard.press("Control+Enter")
  const log = page.getByRole("log")
  await expect(log.getByText(/operazioni chiuse hanno un risultato netto/)).toBeVisible()
  await expect(log.getByRole("region", { name: "Dati letti" }).getByRole("listitem")).toHaveCount(2)
  await expect(question(page)).toHaveValue("")
  await checkAccessibility(page)

  await page.getByRole("checkbox").check()
  await question(page).fill("E le note?")
  await page.getByRole("button", { name: "Chiedi" }).click()
  await expect(log.getByText(/note nel journal/)).toBeVisible()

  await log.getByRole("link", { name: /^Fonte 2: Analisi/ }).first().click()
  await expect(title(page, "Analisi")).toBeFocused()
  await expect(page).toHaveURL(/period=all/)
  await page.goBack()
  await expect(log.getByRole("heading", { name: "Come vanno i miei bot?" })).toBeVisible()
  await page.getByRole("button", { name: "Nuova conversazione" }).click()
  await expect(log).toHaveCount(0)

  await page.getByRole("button", { name: "Esci" }).click()
  await signIn(page)
  await page.getByRole("navigation").getByRole("link", { name: "Assistente" }).click()
  await expect(page.getByRole("region", { name: "Esempi di domande" })).toBeVisible()
})

test("a late answer does not outlive the session", async ({ page }) => {
  await page.goto("/login")
  await signIn(page)
  await saveKey(page, "Anthropic")
  let release = () => {}
  const held = new Promise<void>((resolve) => { release = resolve })
  await page.route("**/api/assistant/questions", async (route) => { await held; await route.continue() })
  await question(page).fill("Domanda riservata")
  await page.getByRole("button", { name: "Chiedi" }).click()
  await expect(page.getByRole("log")).toContainText("Leggo i tuoi dati")
  await page.getByRole("button", { name: "Esci" }).click()
  await signIn(page)
  release()
  await page.getByRole("navigation").getByRole("link", { name: "Assistente" }).click()
  await expect(page.getByRole("region", { name: "Esempi di domande" })).toBeVisible()
  await expect(page.getByText("Domanda riservata")).toHaveCount(0)
})

test("explains failures and an assistant without a service", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await signIn(page)
  await saveKey(page, "OpenAI")
  await page.route("**/api/assistant/questions", (route) => route.fulfill({
    status: 429, contentType: "application/problem+json", body: JSON.stringify({
      type: "about:blank", title: "Too Many Requests", status: 429, code: "assistant_daily_limit", requestId: "test",
    }),
  }))
  await page.goto("/assistant")
  await question(page).fill("DomandaMoltoLungaSenzaSpaziPerControllareLaLarghezzaDellaPaginaDellAssistente")
  await page.getByRole("button", { name: "Chiedi" }).click()
  await expect(page.getByRole("log")).toContainText("Hai usato tutte le domande di oggi")
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.getByRole("button", { name: "Riprendi la domanda" }).click()
  await expect(question(page)).toHaveValue(/^DomandaMoltoLunga/)
  await checkAccessibility(page)

  await page.route("**/api/assistant", (route) => route.fulfill({ json: { enabled: false } }))
  await page.reload()
  await expect(page.getByRole("status")).toHaveText("L’assistente non è attivo.")
  await expect(question(page)).toHaveCount(0)
  await checkAccessibility(page)
})
