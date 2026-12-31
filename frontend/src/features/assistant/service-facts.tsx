import type { AssistantService } from "@/api/generated/types.gen"

// Checked on the services' own pages on 2026-12-31. Check them again before changing or adding one.
const facts: Record<AssistantService, { data: string; policy: string; keys: string }> = {
  openai: {
    data: "OpenAI è un’azienda statunitense. Di norma conserva domande e risposte fino a 30 giorni per i controlli sugli abusi e non le usa per addestrare i modelli, a meno che tu non lo consenta nel tuo account.",
    policy: "https://developers.openai.com/api/docs/guides/your-data",
    keys: "https://platform.openai.com/api-keys",
  },
  anthropic: {
    data: "Anthropic è un’azienda statunitense. Di norma conserva domande e risposte fino a 30 giorni e non le usa per addestrare i modelli. I contenuti segnalati come possibili abusi possono restare più a lungo.",
    policy: "https://privacy.claude.com/en/articles/7996866-how-long-do-you-store-my-organization-s-data",
    keys: "https://platform.claude.com/settings/keys",
  },
  deepseek: {
    data: "DeepSeek è un’azienda cinese e dichiara di conservare i dati in Cina. La sua informativa prevede di usare i testi inviati per addestrare i modelli. Le condizioni dell’API non chiariscono se questo valga anche qui, né per quanto tempo i dati restano.",
    policy: "https://cdn.deepseek.com/policies/en-US/deepseek-privacy-policy.html",
    keys: "https://platform.deepseek.com/api_keys",
  },
}

const link = "underline underline-offset-4"

export function ServiceFacts({ service, name }: { service: AssistantService; name: string }) {
  const { data, policy, keys } = facts[service]
  return (
    <section aria-label="Dove vanno i tuoi dati" aria-live="polite" className="space-y-2 rounded-lg bg-secondary px-4 py-3 text-sm">
      <h2 className="font-medium">Dove vanno i tuoi dati</h2>
      <p>{data}</p>
      <p className="flex flex-wrap gap-x-4 gap-y-1">
        <a href={policy} target="_blank" rel="noreferrer" className={link}>Regole di {name} sui dati</a>
        <a href={keys} target="_blank" rel="noreferrer" className={link}>Crea una chiave su {name}</a>
      </p>
    </section>
  )
}
