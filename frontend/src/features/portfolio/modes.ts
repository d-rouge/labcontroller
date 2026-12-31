import type { BotMode } from "@/api/generated/types.gen"

/** Every mode has its own section, and no page adds amounts of different modes. */
export const modes: Record<BotMode, { label: string; description: string }> = {
  paper: { label: "Paper", description: "Operazioni simulate su prezzi reali, senza denaro reale." },
}
