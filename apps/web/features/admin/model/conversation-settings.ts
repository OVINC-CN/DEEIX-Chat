import type { SettingsGrouped } from "@/shared/api/settings-types";

export type ConversationFieldType = "int" | "bool" | "string" | "password" | "textarea" | "json" | "select" | "tabs" | "button";

export type ConversationVisibilityRule =
  | { field: string; equals: string }
  | { all: ConversationVisibilityRule[] };

export type ConversationSettingsSection = "conversation" | "optionPassthrough";

export type ConversationSettingsField = {
  section: ConversationSettingsSection;
  namespace: "chat";
  key:
    | "conversation_default_model"
    | "conversation_task_model"
    | "default_system_prompt"
    | "process_trace_enabled"
    | "conversation_title_prompt"
    | "conversation_labels_prompt"
    | "model_option_policy_mode"
    | "model_option_allowed_paths"
    | "model_option_denied_paths";
  label: string;
  description: string;
  type: ConversationFieldType;
  placeholder?: string;
  valueSuffix?: string;
  options?: Array<{ label: string; value: string }>;
  visibleWhen?: ConversationVisibilityRule;
  subgroupKey?: string;
};

export const CONVERSATION_TASK_MODEL_FOLLOW = "follow";
export const CONVERSATION_DEFAULT_MODEL_SYSTEM = "";

export const DEFAULT_MODEL_OPTION_ALLOWED_PATHS = "{}";

export const DEFAULT_MODEL_OPTION_DENIED_PATHS = "{}";

type ConversationSettingsTranslator = (key: string) => string;

export function buildConversationSettingsFields(t: ConversationSettingsTranslator): ConversationSettingsField[] {
  return [
    {
      section: "conversation",
      namespace: "chat",
      key: "conversation_default_model",
      label: t("fields.defaultModel.label"),
      description: t("fields.defaultModel.description"),
      type: "select",
      options: [{ label: t("defaultModel.systemRecommended"), value: CONVERSATION_DEFAULT_MODEL_SYSTEM }],
    },
    {
      section: "conversation",
      namespace: "chat",
      key: "conversation_task_model",
      label: t("fields.taskModel.label"),
      description: t("fields.taskModel.description"),
      type: "select",
      options: [{ label: t("taskModel.follow"), value: CONVERSATION_TASK_MODEL_FOLLOW }],
    },
    {
      section: "optionPassthrough",
      namespace: "chat",
      key: "model_option_policy_mode",
      label: t("fields.optionPolicyMode.label"),
      description: t("fields.optionPolicyMode.description"),
      type: "select",
      options: [
        { label: t("policy.allowlist"), value: "allowlist" },
        { label: t("policy.denylist"), value: "denylist" },
        { label: t("policy.disabled"), value: "disabled" },
      ],
    },
    {
      section: "optionPassthrough",
      namespace: "chat",
      key: "model_option_allowed_paths",
      label: t("fields.allowedPaths.label"),
      description: t("fields.allowedPaths.description"),
      type: "json",
      placeholder: DEFAULT_MODEL_OPTION_ALLOWED_PATHS,
    },
    {
      section: "optionPassthrough",
      namespace: "chat",
      key: "model_option_denied_paths",
      label: t("fields.deniedPaths.label"),
      description: t("fields.deniedPaths.description"),
      type: "json",
      placeholder: DEFAULT_MODEL_OPTION_DENIED_PATHS,
    },
    {
      section: "conversation",
      namespace: "chat",
      key: "conversation_title_prompt",
      label: t("fields.titlePrompt.label"),
      description: t("fields.titlePrompt.description"),
      type: "textarea",
      placeholder: t("fields.defaultPromptPlaceholder"),
    },
    {
      section: "conversation",
      namespace: "chat",
      key: "conversation_labels_prompt",
      label: t("fields.labelsPrompt.label"),
      description: t("fields.labelsPrompt.description"),
      type: "textarea",
      placeholder: t("fields.defaultPromptPlaceholder"),
    },
    {
      section: "conversation",
      namespace: "chat",
      key: "default_system_prompt",
      label: t("fields.defaultSystemPrompt.label"),
      description: t("fields.defaultSystemPrompt.description"),
      type: "textarea",
      placeholder: t("fields.defaultSystemPrompt.placeholder"),
    },
    {
      section: "conversation",
      namespace: "chat",
      key: "process_trace_enabled",
      label: t("fields.processTraceEnabled.label"),
      description: t("fields.processTraceEnabled.description"),
      type: "bool",
    },
  ];
}

export function fieldID(field: ConversationSettingsField): string {
  return `${field.namespace}.${field.key}`;
}

export function flattenConversationSettings(grouped: SettingsGrouped): Record<string, string> {
  const result: Record<string, string> = {};
  for (const item of grouped.chat ?? []) {
    result[`chat.${item.key}`] = item.value ?? "";
  }
  return applyConversationDefaults(result);
}

export function applyConversationDefaults(settings: Record<string, string>): Record<string, string> {
  const result = { ...settings };
  if (!(result["chat.conversation_task_model"] ?? "").trim()) {
    result["chat.conversation_task_model"] = CONVERSATION_TASK_MODEL_FOLLOW;
  }
  if (!(result["chat.model_option_policy_mode"] ?? "").trim()) {
    result["chat.model_option_policy_mode"] = "denylist";
  }
  if (!(result["chat.model_option_allowed_paths"] ?? "").trim()) {
    result["chat.model_option_allowed_paths"] = DEFAULT_MODEL_OPTION_ALLOWED_PATHS;
  }
  if (!(result["chat.model_option_denied_paths"] ?? "").trim()) {
    result["chat.model_option_denied_paths"] = DEFAULT_MODEL_OPTION_DENIED_PATHS;
  }


  result["chat.conversation_title_prompt"] = normalizeConversationPromptValue(result["chat.conversation_title_prompt"] ?? "");
  result["chat.conversation_labels_prompt"] = normalizeConversationPromptValue(result["chat.conversation_labels_prompt"] ?? "");
  result["chat.default_system_prompt"] = normalizeConversationPromptValue(result["chat.default_system_prompt"] ?? "");
  return result;
}

export function matchesConversationVisibilityRule(
  rule: ConversationVisibilityRule | undefined,
  settings: Record<string, string>,
): boolean {
  if (!rule) {
    return true;
  }
  if ("all" in rule) {
    return rule.all.every((item) => matchesConversationVisibilityRule(item, settings));
  }
  return (settings[rule.field] ?? "") === rule.equals;
}

export function resolveVisibleConversationFields(
  fields: ConversationSettingsField[],
  settings: Record<string, string>,
): ConversationSettingsField[] {
  return fields.filter((field) => matchesConversationVisibilityRule(field.visibleWhen, settings));
}

function normalizeConversationPromptValue(value: string): string {
  const normalized = value.trim();
  if (!normalized) return "";
  return value;
}

export function toEditorField(field: ConversationSettingsField) {
  return {
    id: fieldID(field),
    label: field.label,
    description: field.description,
    type: field.type,
    placeholder: field.placeholder,
    valueSuffix: field.valueSuffix,
    options: field.options,
  } as const;
}
