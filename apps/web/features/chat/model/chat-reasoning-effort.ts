import { isReasoningEffortLevel, type ReasoningEffortLevel } from "@/entities/model";

export function normalizeMessageReasoningEffort(value: unknown): ReasoningEffortLevel | null {
  const normalized = typeof value === "string" ? value.trim() : "";
  return isReasoningEffortLevel(normalized) ? normalized : null;
}
