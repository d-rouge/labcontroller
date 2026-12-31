import type { BotRun } from "@/api/generated/types.gen"
import { HTTPError } from "@/api/http"
import type { BotCommand } from "./queries"

export type RunStatus = { label: string; tone: "active" | "idle" | "problem"; detail?: string }

const states: Record<BotRun["state"], RunStatus> = {
  neverStarted: { label: "Mai avviato", tone: "idle" },
  starting: { label: "In avvio", tone: "idle" },
  running: { label: "In funzione", tone: "active" },
  paused: { label: "In pausa", tone: "idle", detail: "Non apre nuove posizioni e continua a gestire quella aperta." },
  restarting: { label: "In riavvio", tone: "problem", detail: "Il bot si è interrotto e il controller lo sta riavviando." },
  stopping: { label: "In spegnimento", tone: "idle" },
  stopped: { label: "Fermo", tone: "idle" },
  failed: { label: "Fermo per errore", tone: "problem", detail: "Il bot si è interrotto troppe volte. Resta fermo finché non lo avvii di nuovo." },
}

const blocks: Record<string, string> = {
  daily_trade_limit: "ha raggiunto il numero di operazioni al giorno",
  daily_loss_limit: "ha raggiunto la perdita massima giornaliera",
  drawdown_limit: "ha raggiunto il drawdown massimo",
  spread_limit: "la differenza tra prezzo di acquisto e di vendita è troppo ampia",
  volatility_limit: "il mercato è troppo volatile",
  cooldown: "aspetta dopo l’ultima operazione",
  market_data_unavailable: "da Lighter non arrivano prezzi aggiornati",
}

/** Describes what is known now. After a failed read the last state says nothing about the present, so it is not shown. */
export function runStatus(run: BotRun | undefined, error: unknown): RunStatus {
  if (error) {
    if (error instanceof HTTPError && error.code === "controller_not_configured") {
      return { label: "Controller assente", tone: "problem", detail: "Il pannello non è collegato a un controller, quindi i bot non si possono avviare." }
    }
    return { label: "Irraggiungibile", tone: "problem", detail: "Il controller non risponde, quindi lo stato del bot non è noto. Il pannello riprova da solo." }
  }
  if (!run) return { label: "Verifica dello stato…", tone: "idle" }
  if (!run.responding) {
    return { label: "Non risponde", tone: "problem", detail: "Il bot non dà segni di attività. Se continua, il controller lo riavvia." }
  }
  if (run.state === "running" && run.desired === "paused") return { label: "Pausa in arrivo", tone: "active", detail: "Il bot la applica entro pochi secondi." }
  if (run.state === "paused" && run.desired === "running") return { label: "Ripresa in arrivo", tone: "idle" }
  if (run.state === "running" && run.entriesAllowed === false && run.entriesBlockedBy) {
    const reason = blocks[run.entriesBlockedBy]
    return { ...states.running, detail: `Per ora non apre nuove posizioni: ${reason ?? `motivo ${run.entriesBlockedBy}`}.` }
  }
  return states[run.state]
}

/** Lists the commands that make sense now, the main one first. */
export function availableCommands(run: BotRun): BotCommand[] {
  if (run.state === "neverStarted" || run.state === "stopped" || run.state === "failed") return ["start"]
  if (run.state === "stopping" || run.desired === "stopped") return []
  return [run.desired === "paused" ? "resume" : "pause", "stop"]
}

const refusals: Record<string, string> = {
  revision_conflict: "La configurazione è cambiata dopo che hai aperto la pagina. Ora vedi quella attuale: controllala e riprova.",
  stale_revision: "È già stata avviata una versione più recente di questo bot. Ricarica la pagina.",
  bot_settings_refused: "Il controller ha rifiutato la configurazione. Controlla che il mercato sia disponibile su Lighter.",
  leverage_above_venue_max: "La leva supera il massimo che Lighter consente ora su questo mercato. Riducila e riprova.",
  ledger_conflict: "Mercato e capitale non possono cambiare dopo il primo avvio. Ripristina i valori iniziali o crea un nuovo bot.",
  connection_limit: "Il controller ha già il numero massimo di bot in funzione. Spegnine uno e riprova.",
  bot_active: "Il bot è già in funzione con un’altra configurazione. Spegnilo prima di riavviarlo.",
  bot_stopping: "Il bot si sta ancora spegnendo. Riprova tra qualche secondo.",
  bot_stopped: "Il bot non è in funzione.",
  venue_unavailable: "Lighter non risponde, quindi non si possono controllare mercato e leva. Riprova tra poco.",
  controller_not_configured: "Il pannello non è collegato a un controller.",
}

export function commandError(error: unknown) {
  const known = error instanceof HTTPError && error.code ? refusals[error.code] : undefined
  return known ?? "Il comando non è stato confermato. Controlla lo stato del bot prima di riprovare."
}
