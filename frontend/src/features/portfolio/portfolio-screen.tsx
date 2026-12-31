import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import type { PortfolioBot, PortfolioGroup } from "@/api/generated/types.gen"
import { Loading } from "@/components/load-status"
import { PageHeading } from "@/components/page-heading"
import { Facts } from "@/features/bots/facts"
import { formatDateTime, formatNumber, formatPercent, formatPrice, formatSignedUsd, formatUsd } from "@/features/bots/format"
import { runStatus } from "@/features/bots/run-status"
import { StatusBadge } from "@/features/bots/status-badge"
import { cn } from "@/lib/utils"
import { PortfolioLoadFailure } from "./load-failure"
import { modes } from "./modes"
import { portfolioQuery } from "./queries"
import { botCount, share, signedPercent } from "./values"

export function PortfolioScreen({ scope }: { scope: string }) {
  const { data, error, refetch } = useQuery(portfolioQuery(scope))
  return (
    <main className="mx-auto w-full max-w-6xl px-6 py-10 md:px-10 md:py-14">
      <PageHeading title="Portafoglio" />
      <div className="mt-8">
        {/* After a failed read the old values say nothing about the present, so they are not shown. */}
        {error ? <PortfolioLoadFailure error={error} retry={() => void refetch()} /> : data ? (
          <div className="space-y-14">
            {data.groups.length === 0 && (
              <p className="rounded-xl bg-card p-6 text-muted-foreground ring-1 ring-foreground/10">
                Non hai ancora nessun bot. <Link to="/bots/new" className="text-foreground underline underline-offset-4">Creane uno</Link> e avvialo per vedere qui capitale, posizioni e risultati.
              </p>
            )}
            {data.groups.map((group) => <Group key={group.mode} group={group} />)}
            <Section id="live" title="Live" description="Operazioni con denaro reale.">
              <p className="mt-5 text-sm text-muted-foreground">
                Non puoi ancora avviare bot live. Quando ci saranno, i loro valori staranno qui e non si sommeranno mai agli altri.
              </p>
            </Section>
          </div>
        ) : <Loading />}
      </div>
    </main>
  )
}

function Section({ id, title, description, children }: { id: string; title: string; description: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id}>
      <h2 id={id} className="text-xl font-semibold">{title}</h2>
      <p className="mt-1 text-sm text-muted-foreground">{description}</p>
      {children}
    </section>
  )
}

function Group({ group: { mode, totals, bots } }: { group: PortfolioGroup }) {
  const { label, description } = modes[mode]
  const open = bots.filter(({ results }) => results?.position)
  return (
    <Section id={mode} title={label} description={description}>
      {totals.unreadableBots > 0 && (
        <p role="alert" className="mt-4 text-sm text-destructive">
          I totali non comprendono {botCount(totals.unreadableBots)}: i risultati salvati non si possono leggere e il file va controllato sul server.
        </p>
      )}
      {totals.countedBots === 0 ? (
        <p className="mt-5 text-sm text-muted-foreground">Nessun bot ha ancora risultati.</p>
      ) : (
        <>
          <p className="mt-5 text-4xl font-semibold tracking-[-0.04em] md:text-5xl">
            {formatUsd(totals.equityUsd)}{" "}
            <span className="block text-base font-medium tracking-normal text-muted-foreground sm:inline">
              {signedPercent(share(Number(totals.equityUsd) - Number(totals.capitalUsd), totals.capitalUsd))} sul capitale assegnato
            </span>
          </p>
          <p className="mt-2 text-sm text-muted-foreground">
            Somma di {botCount(totals.countedBots)}
            {totals.neverStartedBots > 0 && `, senza ${botCount(totals.neverStartedBots)} mai ${totals.neverStartedBots === 1 ? "avviato" : "avviati"}`}.
            {totals.fundingPending && " Il funding più recente potrebbe mancare."}
          </p>
          <div className="mt-6 grid gap-x-12 gap-y-10 md:grid-cols-2">
            <Facts title="Capitale" rows={[
              ["Capitale assegnato", formatUsd(totals.capitalUsd)],
              ["Risultato realizzato", formatSignedUsd(totals.realizedPnlUsd)],
              ["Saldo", formatUsd(totals.balanceUsd)],
              ["Risultato delle posizioni aperte", formatSignedUsd(totals.unrealizedPnlUsd)],
              ["Valore attuale", formatUsd(totals.equityUsd)],
            ]} />
            <Facts title="Attività" rows={[
              ["Posizioni aperte", formatNumber(totals.openPositions)],
              ["Valore delle posizioni", formatUsd(totals.positionsValueUsd)],
              ["Operazioni chiuse", formatNumber(totals.closedTrades)],
              ["In guadagno", totals.closedTrades === 0 ? "Nessuna chiusa" : `${formatNumber(totals.winningTrades)} (${formatPercent(totals.winningTrades / totals.closedTrades, 0)})`],
              ["Commissioni, già incluse", formatUsd(totals.feesUsd)],
              ["Funding pagato, già incluso", formatUsd(totals.fundingUsd)],
            ]} />
          </div>
        </>
      )}
      <BotTable bots={bots} total={totals.capitalUsd} />
      {open.length > 0 && <PositionTable bots={open} />}
      <Link to="/analysis" search={{ mode }} className="mt-8 inline-block underline underline-offset-4">Analizza le operazioni chiuse</Link>
    </Section>
  )
}

const wide = "hidden md:table-cell"
const head = "border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:pr-4 [&>th]:font-normal"
const body = "border-b border-border align-top [&>*]:py-3 [&>*]:pr-4"
const number = "text-right last:!pr-0"

function BotTable({ bots, total }: { bots: PortfolioBot[]; total: string }) {
  return (
    <section aria-label="Capitale per bot" className="mt-10">
      <h3 className="font-semibold">Capitale per bot</h3>
      <table className="mt-3 w-full text-sm tabular-nums">
        <thead>
          <tr className={head}>
            <th scope="col">Bot</th>
            <th scope="col" className={wide}>Stato</th>
            <th scope="col" className={wide}>Quota del capitale</th>
            <th scope="col" className={number}>Capitale</th>
            <th scope="col" className={cn(number, wide)}>Valore attuale</th>
            <th scope="col" className={number}>Risultato</th>
          </tr>
        </thead>
        <tbody>
          {bots.map(({ name, market, capitalUsd, run, results }) => {
            const result = results && Number(results.equityUsd) - Number(results.capitalUsd)
            return (
              <tr key={run.botId} className={body}>
                <th scope="row" className="text-left font-medium wrap-anywhere">
                  <Link to="/bots/$botId" params={{ botId: run.botId }} className="underline underline-offset-4">{name}</Link>
                  <span className="block font-normal text-muted-foreground">{market}</span>
                </th>
                <td className={wide}><StatusBadge status={runStatus(run, undefined)} /></td>
                <td className={wide}>{results ? <Share value={share(Number(capitalUsd), total)} /> : "–"}</td>
                <td className={number}>{formatUsd(capitalUsd)}</td>
                <td className={cn(number, wide)}>{results ? formatUsd(results.equityUsd) : "–"}</td>
                <td className={cn(number, "font-medium", result !== undefined && result < 0 && "text-destructive")}>
                  {result !== undefined ? (
                    <>
                      {formatSignedUsd(String(result))}
                      <span className="block font-normal text-muted-foreground">{signedPercent(share(result, capitalUsd))}</span>
                    </>
                  ) : run.state === "neverStarted" ? "Non contato" : <span className="text-destructive">Illeggibile</span>}
                </td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </section>
  )
}

function Share({ value }: { value: number }) {
  return (
    <span className="flex items-center gap-3">
      <span aria-hidden="true" className="h-2 w-24 overflow-hidden rounded-full bg-secondary">
        <span className="block h-full rounded-full bg-chart" style={{ width: `${value * 100}%` }} />
      </span>
      {formatPercent(value, 1)}
    </span>
  )
}

function PositionTable({ bots }: { bots: PortfolioBot[] }) {
  return (
    <section aria-label="Posizioni aperte" className="mt-10">
      <h3 className="font-semibold">Posizioni aperte</h3>
      <table className="mt-3 w-full text-sm tabular-nums">
        <thead>
          <tr className={head}>
            <th scope="col">Posizione</th>
            <th scope="col" className={wide}>Quantità</th>
            <th scope="col" className={wide}>Ingresso</th>
            <th scope="col" className={wide}>Prezzo attuale</th>
            <th scope="col" className={number}>Valore</th>
            <th scope="col" className={number}>Risultato</th>
          </tr>
        </thead>
        <tbody>
          {bots.map(({ name, market, run, results, positionValueUsd }) => {
            const position = results?.position
            if (!position || positionValueUsd === undefined) return null
            const unattended = run.state === "stopped" || run.state === "failed"
            return (
              <tr key={run.botId} className={body}>
                <th scope="row" className="text-left font-medium wrap-anywhere">
                  <Link to="/bots/$botId/trades/$tradeId" params={{ botId: run.botId, tradeId: position.tradeId }} className="underline underline-offset-4">
                    {market} {position.direction === "long" ? "long" : "short"}
                  </Link>
                  <span className="block font-normal text-muted-foreground">{name}</span>
                  {unattended && <span className="block font-normal text-destructive">Bot fermo: nessuno la sta gestendo</span>}
                </th>
                <td className={wide}>{formatPrice(position.quantity)}</td>
                <td className={wide}>{formatPrice(position.entryPrice)}</td>
                <td className={wide}>
                  {formatPrice(position.markPrice)}
                  <span className="block text-muted-foreground"><time dateTime={position.markedAt}>{formatDateTime(position.markedAt)}</time></span>
                </td>
                <td className={number}>{formatUsd(positionValueUsd)}</td>
                <td className={cn(number, "font-medium", Number(position.unrealizedPnlUsd) < 0 && "text-destructive")}>{formatSignedUsd(position.unrealizedPnlUsd)}</td>
              </tr>
            )
          })}
        </tbody>
      </table>
    </section>
  )
}
