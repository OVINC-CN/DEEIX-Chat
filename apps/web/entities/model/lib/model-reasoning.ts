import type { PublicModelReasoningDTO } from "@/shared/api/model-types";
import { isOneOf } from "@/shared/lib/type-guards";

// Canonical reasoning effort levels, ordered from lowest to highest. The backend maps the
// selected level to each upstream protocol's native form; the frontend only uses this set.
// The level union comes from the generated API contract; this runtime list must enumerate it in order.
export type ReasoningEffortLevel = PublicModelReasoningDTO["default"];

const REASONING_EFFORT_LEVELS = [
  "none",
  "minimal",
  "low",
  "medium",
  "high",
  "xhigh",
  "max",
] as const satisfies readonly ReasoningEffortLevel[];

export const isReasoningEffortLevel = isOneOf(REASONING_EFFORT_LEVELS);
