import {
  isConversationOptionsObject,
  sanitizeConversationOptions,
} from "@/features/chat/model/conversation-options";
import type { ConversationOptions } from "@/shared/api/conversation-types";

const MODEL_OPTIONS_STORAGE_PREFIX = "deeix-chat:chat-model-options:";
// The serialized value keeps snapshots stable. Undefined marks a change held in memory after a storage failure.
const snapshots = new Map<string, { raw: string | null | undefined; options: ConversationOptions | null }>();
const changes = new EventTarget();

function modelOptionsStorageKey(platformModelName: string): string {
  return `${MODEL_OPTIONS_STORAGE_PREFIX}${encodeURIComponent(platformModelName)}`;
}

export function readCachedModelOptions(platformModelName: string): ConversationOptions | null {
  if (!platformModelName || typeof window === "undefined") {
    return null;
  }
  const previous = snapshots.get(platformModelName);
  if (previous && previous.raw === undefined) {
    return previous.options;
  }
  let raw: string | null;
  try {
    raw = window.localStorage.getItem(modelOptionsStorageKey(platformModelName));
  } catch {
    return previous?.options ?? null;
  }
  if (previous?.raw === raw) {
    return previous.options;
  }
  let options: ConversationOptions | null = null;
  try {
    if (raw) {
      const parsed: unknown = JSON.parse(raw);
      options = isConversationOptionsObject(parsed) ? sanitizeConversationOptions(parsed) : null;
    }
  } catch {
    // A missing or unreadable cache uses the model defaults.
  }
  snapshots.set(platformModelName, { raw, options });
  return options;
}

export function subscribeCachedModelOptions(platformModelName: string, onChange: () => void): () => void {
  if (!platformModelName || typeof window === "undefined") {
    return () => {};
  }
  const key = modelOptionsStorageKey(platformModelName);
  const onStorage = (event: StorageEvent) => {
    if (event.key === key || event.key === null) {
      onChange();
    }
  };
  changes.addEventListener(key, onChange);
  window.addEventListener("storage", onStorage);
  return () => {
    changes.removeEventListener(key, onChange);
    window.removeEventListener("storage", onStorage);
  };
}

export function writeCachedModelOptions(
  platformModelName: string,
  options: ConversationOptions,
): void {
  if (typeof window === "undefined") {
    return;
  }
  const normalized = sanitizeConversationOptions(options);
  const key = modelOptionsStorageKey(platformModelName);
  let raw: string | undefined;
  try {
    const serialized = JSON.stringify(normalized);
    window.localStorage.setItem(key, serialized);
    raw = serialized;
  } catch {
    // Keep the current page usable when browser storage is unavailable.
  }
  snapshots.set(platformModelName, { raw, options: normalized });
  changes.dispatchEvent(new Event(key));
}

export function removeCachedModelOptions(platformModelName: string): void {
  if (typeof window === "undefined") {
    return;
  }
  const key = modelOptionsStorageKey(platformModelName);
  let raw: null | undefined;
  try {
    window.localStorage.removeItem(key);
    raw = null;
  } catch {
    // Keep the current page usable when browser storage is unavailable.
  }
  snapshots.set(platformModelName, { raw, options: null });
  changes.dispatchEvent(new Event(key));
}
