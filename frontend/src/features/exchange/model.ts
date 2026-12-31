import type { ExchangeAccount, ExchangeAccountList } from "@/api/generated/types.gen"
import { zNewExchangeAccount, zNewExchangeKey } from "@/api/generated/zod.gen"
import { HTTPError, NetworkError } from "@/api/http"

export const newAccountValues = { name: "", address: "" }
export const newKeyValues = { label: "", secret: "" }

type Errors<Values> = Partial<Record<keyof Values, string>>

const nameError = "Inserisci un nome di al massimo 64 caratteri."

export function checkAccount({ name, address }: typeof newAccountValues) {
  const errors: Errors<typeof newAccountValues> = {}
  if (!zNewExchangeAccount.shape.name.safeParse(name.trim()).success) errors.name = nameError
  if (!zNewExchangeAccount.shape.address.safeParse(address.trim()).success) {
    errors.address = "Inserisci l’indirizzo pubblico completo: 0x seguito da 40 cifre esadecimali."
  }
  return errors
}

/** The messages never repeat what was typed, because it can be a private key. */
export function checkKey({ label, secret }: typeof newKeyValues) {
  const errors: Errors<typeof newKeyValues> = {}
  if (!zNewExchangeKey.shape.label.safeParse(label.trim()).success) errors.label = nameError
  if (/^0x[0-9a-fA-F]{40}$/.test(secret.trim())) {
    errors.secret = "Questo è un indirizzo. Serve la chiave privata del wallet API, che ha 64 cifre esadecimali."
  } else if (!secretPattern.test(secret.trim())) {
    errors.secret = "Inserisci la chiave privata del wallet API: 64 cifre esadecimali, con o senza 0x."
  }
  return errors
}

// The generated response schema leaves out write-only fields, so the pattern of the contract is repeated here.
const secretPattern = /^(0x)?[0-9a-fA-F]{64}$/

export const shortAddress = (address: string) => `${address.slice(0, 6)}…${address.slice(-4)}`

export function findAccount(list: ExchangeAccountList | undefined, accountId: string | undefined): ExchangeAccount | undefined {
  return list?.items.find((account) => account.accountId === accountId)
}

const failures: Record<string, string> = {
  invalid_request: "Il server ha rifiutato i dati. Controlla i valori inseriti.",
  invalid_address: "L’indirizzo non è valido.",
  invalid_key: "La chiave non è valida. Copiala di nuovo da Hyperliquid.",
  account_key_refused: "Questa è la chiave del conto stesso, che può anche prelevare. Usa quella di un wallet API.",
  key_not_authorized: "Questo conto non ha approvato il wallet API su Hyperliquid testnet, oppure l’approvazione è scaduta. Controlla di aver scelto il conto giusto.",
  mainnet_disabled: "I conti con denaro reale non sono ancora disponibili.",
  exchange_disabled: "Il controller non è ancora configurato per i bot su exchange.",
  account_exists: "Hai già registrato questo conto.",
  key_exists: "Questa chiave è già registrata. Crea un wallet API per ogni bot.",
  account_in_use: "Un bot ha già lavorato con questo conto, quindi il conto va conservato insieme ai suoi risultati.",
  key_in_use: "Un bot attivo usa questa chiave. Spegnilo prima di eliminarla.",
  account_not_found: "Questo conto non esiste più. Ricarica la pagina.",
  key_not_found: "Questa chiave non esiste più. Ricarica la pagina.",
  limit_reached: "Hai raggiunto il numero massimo di conti o di chiavi. Elimina quelli che non usi.",
  venue_unavailable: "Hyperliquid testnet non risponde, quindi la chiave non si può controllare e non è stata salvata. Riprova tra poco.",
  controller_not_configured: "Il pannello non è collegato a un controller.",
}

export function accountFailure(error: unknown) {
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Ricarica la pagina prima di riprovare."
  return (error instanceof HTTPError && error.code && failures[error.code]) || "Operazione non confermata. Ricarica la pagina prima di riprovare."
}
