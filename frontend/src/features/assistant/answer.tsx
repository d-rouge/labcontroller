import type { AssistantAnswer } from "@/api/generated/types.gen"
import { formatDateTime } from "@/features/bots/format"
import { answerBlocks, citesSources, sourceLabel, type Part } from "./model"
import { SourceLink } from "./source-link"

export function Answer({ answer }: { answer: AssistantAnswer }) {
  return (
    <>
      <div className="max-w-3xl space-y-3 leading-relaxed wrap-anywhere">
        {answerBlocks(answer).map(({ list, lines }, index) => list ? (
          <ul key={index} className="list-disc space-y-1.5 pl-5">
            {lines.map((parts, line) => <li key={line}><Line parts={parts} /></li>)}
          </ul>
        ) : lines.map((parts, line) => <p key={`${index}-${line}`}><Line parts={parts} /></p>))}
      </div>
      {!citesSources(answer) && (
        <p className="mt-4 max-w-3xl text-sm text-muted-foreground">
          Questa risposta non indica dati del pannello a sostegno: trattala come una spiegazione generale.
        </p>
      )}
      {answer.sources.length > 0 && (
        <section aria-label="Dati letti" className="mt-5 border-t border-border pt-4 text-sm">
          <h3 className="font-medium">Dati letti per rispondere</h3>
          <ol className="mt-2 space-y-1.5">
            {answer.sources.map((source) => (
              <li key={source.number} className="flex gap-2">
                <span className="w-7 shrink-0 text-muted-foreground tabular-nums">[{source.number}]</span>
                <span className="min-w-0 wrap-anywhere">
                  <SourceLink source={source} className="underline underline-offset-4">{sourceLabel(source)}</SourceLink>
                  <span className="text-muted-foreground">, letto il <time dateTime={source.readAt}>{formatDateTime(source.readAt)}</time></span>
                </span>
              </li>
            ))}
          </ol>
        </section>
      )}
    </>
  )
}

function Line({ parts }: { parts: Part[] }) {
  return parts.map((part, index) => "text" in part ? part.text : (
    <SourceLink key={index} source={part.source} aria-label={`Fonte ${part.source.number}: ${sourceLabel(part.source)}`}
      className="rounded px-0.5 text-sm font-medium text-primary underline underline-offset-4 tabular-nums">
      [{part.source.number}]
    </SourceLink>
  ))
}
