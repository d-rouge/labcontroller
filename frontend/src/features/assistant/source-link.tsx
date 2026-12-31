import { Link } from "@tanstack/react-router"
import type { ReactNode } from "react"
import type { AssistantSource } from "@/api/generated/types.gen"

type LinkProps = { className?: string; "aria-label"?: string; children: ReactNode }

/** Opens the page that shows the data of a source, with the same filters. */
export function SourceLink({ source, ...props }: { source: AssistantSource } & LinkProps) {
  const { kind, mode, period, botId, entryId, backtestId, text, tag, from, to } = source
  switch (kind) {
    case "portfolio":
      return <Link to="/portfolio" {...props} />
    case "analysis":
      return <Link to="/analysis" search={{ mode, period, botId }} {...props} />
    case "trades":
      if (botId) return <Link to="/bots/$botId" params={{ botId }} {...props} />
      break
    case "backtests":
      return <Link to="/backtests" {...props} />
    case "backtestTrades":
      if (backtestId) return <Link to="/backtests/$backtestId" params={{ backtestId }} {...props} />
      break
    case "journal":
      return <Link to="/journal" search={{ text, tag, botId, from, to }} {...props} />
    case "journalEntry":
      if (entryId) return <Link to="/journal/$entryId" params={{ entryId }} {...props} />
      break
  }
  return <Link to="/bots" {...props} />
}
