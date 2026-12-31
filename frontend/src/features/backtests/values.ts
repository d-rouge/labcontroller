import type { Backtest, BacktestSettings, BacktestStrategy } from "@/api/generated/types.gen"
import { HTTPError, NetworkError } from "@/api/http"
import type { Fact } from "@/features/bots/facts"
import { formatNumber, formatPercent } from "@/features/bots/format"
import type { RunStatus } from "@/features/bots/run-status"
import { emaAtrFacts } from "@/features/bots/settings-facts"
import { formatUtcDay } from "@/features/portfolio/values"

export const strategies: Record<BacktestStrategy["kind"], { name: string; use: string }> = {
  emaAtrPullback: { name: "EMA/ATR", use: "Può diventare un bot" },
  regimeRouter: { name: "Regime Router", use: "Solo backtest" },
}

export const strategyFacts = (strategy: BacktestStrategy): Fact[] => strategy.kind === "emaAtrPullback"
  ? emaAtrFacts(strategy)
  : [["Candele", "15m"], ["Ampiezza dello stop", `${formatNumber(strategy.stopScale)} × quella calcolata`]]

export const formatPeriod = ({ from, to }: BacktestSettings) => `${formatUtcDay(Date.parse(from))} – ${formatUtcDay(Date.parse(to))}`

const failures: Record<string, string> = {
  no_history: "Lighter non ha tutti i dati di questo mercato nel periodo scelto. Prova con un periodo più recente.",
  venue_unavailable: "Lighter non ha risposto durante lo scaricamento dei dati. Riprova tra poco.",
  data_unusable: "I dati ricevuti da Lighter hanno buchi o valori non validi in questo periodo.",
  out_of_memory: "Il backtest ha superato la memoria disponibile. Prova con un periodo più breve.",
  worker_lost: "Il backtest è stato interrotto più volte dal riavvio del controller. Avvialo di nuovo.",
}

const percentDone = (progress = 0) => formatPercent(Math.floor(progress * 100) / 100, 0)

export function backtestStatus({ state, progress, error }: Backtest): RunStatus {
  switch (state) {
    case "queued": return { label: "In coda", tone: "idle", detail: "Parte da solo quando finiscono i backtest che lo precedono." }
    case "preparing": return { label: `Scarica i dati, ${percentDone(progress)}`, tone: "active", detail: "I dati di mercato già scaricati si riusano nei backtest successivi." }
    case "running": return { label: `In corso, ${percentDone(progress)}`, tone: "active", detail: "Puoi chiudere questa pagina: il backtest continua sul server." }
    case "completed": return { label: "Completato", tone: "idle" }
    case "cancelled": return { label: "Annullato", tone: "idle", detail: "I risultati parziali sono stati scartati." }
    case "failed": return { label: "Non riuscito", tone: "problem", detail: (error && failures[error.code]) ?? "Il motore di simulazione si è interrotto." }
  }
}

const refusals: Record<string, string> = {
  backtest_settings_refused: "Il controller ha rifiutato la richiesta. Controlla che il mercato sia su Lighter e che il periodo finisca al più tardi ieri.",
  leverage_above_venue_max: "La leva supera il massimo che Lighter consente ora su questo mercato. Riducila e riprova.",
  backtest_queue_full: "Hai già 20 backtest in coda o in corso. Aspetta che ne finisca uno, oppure annullane uno.",
  venue_unavailable: "Lighter non risponde, quindi non si possono controllare mercato e leva. Riprova tra poco.",
  controller_not_configured: "Il pannello non è collegato a un controller, quindi i backtest non si possono avviare.",
  permission_denied: "Il tuo account non può avviare backtest.",
}

export function createError(error: unknown) {
  const known = error instanceof HTTPError && error.code ? refusals[error.code] : undefined
  if (known) return known
  if (error instanceof HTTPError && error.status < 500) return "Il server ha rifiutato la richiesta. Controlla i valori inseriti."
  if (error instanceof NetworkError) return "Impossibile raggiungere il server. Controlla la connessione, poi guarda nell’elenco se il backtest è stato creato."
  return "Il controller non ha confermato la richiesta. Prima di riprovare guarda nell’elenco: il backtest potrebbe essere già in coda."
}
