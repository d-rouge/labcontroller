import { Link } from "@tanstack/react-router"
import type { BotTrade } from "@/api/generated/types.gen"
import { cn } from "@/lib/utils"
import { formatAveragePrice, formatDateTime, formatPrice, formatSignedUsd } from "./format"
import { reasonLabel } from "./trade-labels"

/** The trades of a bot link to their page. Those of a backtest have none. */
export function TradeTable({ trades, botId }: { trades: BotTrade[]; botId?: string }) {
  if (trades.length === 0) return <p className="text-sm text-muted-foreground">Nessuna operazione.</p>
  const wide = "hidden sm:table-cell"
  return (
    <table className="w-full text-sm tabular-nums">
      <thead>
        <tr className="border-y border-border text-left text-muted-foreground [&>th]:py-2.5 [&>th]:pr-4 [&>th]:font-normal">
          <th scope="col">Apertura</th>
          <th scope="col">Direzione</th>
          <th scope="col" className={wide}>Ingresso</th>
          <th scope="col" className={wide}>Uscita</th>
          <th scope="col" className={wide}>Chiusa per</th>
          <th scope="col" className="!pr-0 text-right">Risultato</th>
        </tr>
      </thead>
      <tbody>
        {trades.map((trade) => (
          <tr key={trade.tradeId} className="border-b border-border [&>td]:py-2.5 [&>td]:pr-4">
            <td>
              {botId === undefined ? formatDateTime(trade.openedAt) : (
                <Link to="/bots/$botId/trades/$tradeId" params={{ botId, tradeId: trade.tradeId }} className="underline underline-offset-4">
                  {formatDateTime(trade.openedAt)}
                </Link>
              )}
            </td>
            <td>{trade.direction === "long" ? "Long" : "Short"}</td>
            <td className={wide}>{formatPrice(trade.entryPrice)}</td>
            <td className={wide}>{trade.exitPrice === undefined ? "–" : formatAveragePrice(trade.exitPrice)}</td>
            <td className={wide}>{trade.closedAt === undefined ? "Ancora aperta" : trade.exitReason && reasonLabel(trade.exitReason)}</td>
            <td className={cn("!pr-0 text-right font-medium", Number(trade.pnlUsd) < 0 && "text-destructive")}>{formatSignedUsd(trade.pnlUsd)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
