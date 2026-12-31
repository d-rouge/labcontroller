import { expect, test, type Page } from "@playwright/test"
import { checkAccessibility, signIn } from "./support"

const title = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true })
const field = (page: Page, name: string) => page.getByRole("textbox", { name })

async function addAccount(page: Page, name: string, digit: string) {
  await page.goto("/exchange-accounts")
  await field(page, "Nome del conto").fill(name)
  await field(page, "Indirizzo pubblico").fill(`0x${digit.repeat(40)}`)
  await page.getByRole("button", { name: "Registra conto" }).click()
  await expect(page.getByRole("region", { name })).toBeVisible()
}

async function addKey(page: Page, account: string, label: string, secret: string) {
  await page.getByRole("button", { name: `Aggiungi chiave a ${account}` }).click()
  await field(page, "Nome della chiave").fill(label)
  await page.getByLabel("Chiave privata del wallet API").fill(secret)
  await page.getByRole("button", { name: "Salva chiave" }).click()
}

async function createBot(page: Page, name: string, account: string, key: string, market: string) {
  await page.goto("/bots/new")
  await field(page, "Nome").fill(name)
  await page.getByRole("combobox", { name: "Modalità" }).selectOption("testnet")
  await page.getByRole("combobox", { name: "Conto" }).selectOption({ label: account })
  await page.getByRole("combobox", { name: "Chiave" }).selectOption({ label: key })
  await page.getByRole("combobox", { name: "Mercato" }).fill(market)
  await page.getByRole("button", { name: "Crea bot" }).click()
  await expect(title(page, name)).toBeVisible()
}

test("runs two bots of one testnet account and keeps their keys out of the page", async ({ page }) => {
  const secret = "c1".repeat(32)
  await page.goto("/login")
  await signIn(page)
  await page.getByRole("navigation").getByRole("link", { name: "Conti" }).click()
  await expect(title(page, "Conti")).toBeFocused()
  await checkAccessibility(page)
  await page.getByRole("button", { name: "Registra conto" }).click()
  await expect(field(page, "Nome del conto")).toBeFocused()

  await addAccount(page, "Conto di prova", "a")
  const account = page.getByRole("region", { name: "Conto di prova" })
  await addKey(page, "Conto di prova", "Chiave BTC", "0".repeat(63) + "1")
  await expect(account.getByRole("alert")).toContainText("non ha approvato il wallet API")
  await checkAccessibility(page)
  await page.getByLabel("Chiave privata del wallet API").fill(secret)
  await page.getByRole("button", { name: "Salva chiave" }).click()
  await expect(account.getByRole("listitem").filter({ hasText: "Chiave BTC" })).toContainText("Libera")
  await expect(page.getByRole("button", { name: "Aggiungi chiave a Conto di prova" })).toBeFocused()
  expect(await page.content()).not.toContain(secret)
  await addKey(page, "Conto di prova", "Chiave ETH", "c2".repeat(32))
  await expect(account.getByRole("listitem")).toHaveCount(2)

  const state = page.getByRole("region", { name: "Stato" })
  for (const market of ["BTC", "ETH"]) {
    await createBot(page, `Testnet ${market}`, "Conto di prova", `Chiave ${market}`, market)
    await expect(page.getByText("Conto di prova")).toBeVisible()
    await state.getByRole("button", { name: "Avvia" }).click()
    await expect(state.getByRole("status")).toContainText("In pausa")
    await state.getByRole("button", { name: "Riprendi" }).click()
    await expect(state.getByRole("status")).toHaveText("In funzione")
  }
  await expect(page.getByRole("region", { name: "Controllo giornaliero" })).toContainText("coincidono")
  await checkAccessibility(page)
  await state.getByRole("button", { name: "Spegni" }).click()
  await expect(state.getByRole("group")).toContainText("resta aperta con il suo stop")

  await createBot(page, "Stesso mercato", "Conto di prova", "Chiave BTC (in uso da un altro bot)", "BTC")
  await state.getByRole("button", { name: "Avvia" }).click()
  await expect(state.getByRole("alert")).toContainText("usa la stessa chiave")

  await page.goto("/portfolio")
  await expect(page.getByRole("heading", { name: "Testnet" })).toBeVisible()
  await page.goto("/exchange-accounts")
  await expect(account.getByRole("link", { name: "In uso da un bot" })).toHaveCount(2)
  await expect(account.getByRole("button", { name: /Elimina/ })).toHaveCount(0)
})

test("deletes an unused key and an unused account by keyboard", async ({ page }) => {
  await page.goto("/login")
  await signIn(page, "analyst")
  await addAccount(page, "Da eliminare", "b")
  const account = page.getByRole("region", { name: "Da eliminare" })
  await addKey(page, "Da eliminare", "Inutile", "d1".repeat(32))
  await account.getByRole("button", { name: "Elimina: Inutile" }).focus()
  await page.keyboard.press("Enter")
  await expect(account.getByText("Eliminare la chiave Inutile?")).toBeFocused()
  await page.keyboard.press("Tab")
  await expect(account.getByRole("button", { name: "Elimina definitivamente" })).toBeFocused()
  await page.keyboard.press("Enter")
  await expect(account.getByText("Nessuna chiave")).toBeVisible()
  await expect(account.getByRole("heading")).toBeFocused()
  await account.getByRole("button", { name: "Elimina conto: Da eliminare" }).click()
  await checkAccessibility(page)
  await account.getByRole("button", { name: "Elimina definitivamente" }).click()
  await expect(account).toHaveCount(0)
})

test("fits the accounts page on a narrow screen", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 })
  await page.goto("/login")
  await signIn(page)
  await addAccount(page, "NomeMoltoLungoSenzaSpaziPerControllareLaLarghezza", "e")
  await addKey(page, "NomeMoltoLungoSenzaSpaziPerControllareLaLarghezza", "Chiave", "e1".repeat(32))
  await expect(page.getByText("Libera")).toBeVisible()
  await page.getByRole("button", { name: "Aggiungi chiave a NomeMolto" }).click()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await checkAccessibility(page)
})
