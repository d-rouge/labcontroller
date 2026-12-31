import { expect, it } from "vitest"
import type { AssistantSource } from "@/api/generated/types.gen"
import { answerBlocks, citesSources, history, sourceLabel } from "./model"

const portfolio: AssistantSource = { number: 1, kind: "portfolio", readAt: "2026-12-31T20:00:00Z" }

it("turns only the marks of known sources into references", () => {
  const answer = { answer: "Il **totale** è 10 [1].\n\n- Primo [7]\n- Secondo\nFine <b>qui</b>", sources: [portfolio], remainingQuestions: 1 }
  expect(answerBlocks(answer)).toEqual([
    { list: false, lines: [[{ text: "Il totale è 10 " }, { source: portfolio }, { text: "." }]] },
    { list: true, lines: [[{ text: "Primo " }, { text: "[7]" }], [{ text: "Secondo" }]] },
    { list: false, lines: [[{ text: "Fine <b>qui</b>" }]] },
  ])
  expect(citesSources(answer)).toBe(true)
  expect(citesSources({ ...answer, answer: "Non lo so [7]." })).toBe(false)
})

it("sends only answered questions, within the limits of the contract", () => {
  const answered = Array.from({ length: 8 }, (_, index) => ({
    id: String(index), question: `domanda ${index}`, answer: { answer: "x".repeat(9000), sources: [], remainingQuestions: 1 },
  }))
  const sent = history([...answered, { id: "failed", question: "fallita", error: new Error() }, { id: "open", question: "aperta" }])
  expect(sent).toHaveLength(6)
  expect(sent[0]?.question).toBe("domanda 2")
  expect(sent[5]?.answer).toHaveLength(8000)
})

it("describes a source with its filters", () => {
  expect(sourceLabel({ ...portfolio, kind: "analysis", mode: "paper", period: "30d", botName: "Alfa" })).toBe("Analisi, paper, ultimi 30 giorni, bot Alfa")
  expect(sourceLabel({ ...portfolio, kind: "journal", tag: "errori" })).toBe("Note del journal, etichetta errori")
})
