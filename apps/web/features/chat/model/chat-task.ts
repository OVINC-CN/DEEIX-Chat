import type { ChatModelOption, PendingAttachment } from "@/features/chat/types/chat-runtime";
import type { ChatAreaMessage } from "@/features/chat/types/messages";
import type { ConversationOptions } from "@/shared/api/conversation-types";
import { isRecord } from "@/shared/lib/type-guards";

export type ChatSubmitTask = "chat" | "image_generation" | "image_edit" | "video_generation" | "video_extension";
export type ChatSubmitBlockReason =
  | "image_edit_input_required"
  | "image_edit_unsupported"
  | "image_generation_rejects_attachments"
  | "image_task_rejects_non_image_attachments"
  | "video_generation_too_many_images"
  | "video_task_rejects_non_image_attachments"
  | "video_extension_requires_single_mp4"
  | "video_extension_unsupported"
  | "model_task_unsupported";

export type ChatSubmitDecision = {
  task: ChatSubmitTask;
  blockedReason: ChatSubmitBlockReason | null;
  attachmentCount: number;
  imageAttachmentCount: number;
  nonImageAttachmentCount: number;
  supportsChat: boolean;
  supportsImageGeneration: boolean;
  supportsImageEdit: boolean;
  supportsVideoGeneration: boolean;
  supportsVideoExtension: boolean;
};

function isImageAttachment(item: PendingAttachment): boolean {
  return item.fileCategory === "image" || item.mimeType.toLowerCase().startsWith("image/");
}

function isMP4Attachment(item: PendingAttachment): boolean {
  return item.mimeType.toLowerCase() === "video/mp4" || item.detectedMime?.toLowerCase() === "video/mp4";
}

function isVideoAttachment(item: PendingAttachment): boolean {
  return item.mimeType.toLowerCase().startsWith("video/") || item.detectedMime?.toLowerCase().startsWith("video/") === true;
}

function buildDecision(
  task: ChatSubmitTask,
  blockedReason: ChatSubmitBlockReason | null,
  input: Omit<ChatSubmitDecision, "task" | "blockedReason">,
): ChatSubmitDecision {
  return {
    task,
    blockedReason,
    ...input,
  };
}

function optionObject(value: unknown): Record<string, unknown> | null {
  return isRecord(value) ? value : null;
}

function responseFormatType(value: unknown): "image" | "video" | "text" | "" {
  if (Array.isArray(value)) {
    if (value.some((item) => responseFormatType(item) === "video")) return "video";
    if (value.some((item) => responseFormatType(item) === "image")) return "image";
    if (value.some((item) => responseFormatType(item) === "text")) return "text";
    return "";
  }
  const format = optionObject(value);
  const type = typeof format?.type === "string" ? format.type.trim().toLowerCase() : "";
  if (type === "image" || type === "video" || type === "text") {
    return type;
  }
  return "";
}

function requestedResponseType(options?: ConversationOptions): "image" | "video" | "text" | "" {
  if (!options) {
    return "";
  }
  return responseFormatType(options.response_format);
}

export function hasGeneratedImage(messages: readonly ChatAreaMessage[]): boolean {
  return messages.some((item) => item.role === "assistant"
    && (item.status === "success" || item.status === "interrupted" || !item.status)
    && item.attachments?.some((attachment) => attachment.kind === "image" || attachment.mimeType.startsWith("image/")));
}

export function shouldContinueImageEdit(
  hasImageHistory: boolean,
  selected: ChatModelOption | null,
  attachments: PendingAttachment[],
  options: ConversationOptions,
): boolean {
  if (attachments.some((item) => item.imageEditSource)) return true;
  if (!hasImageHistory || attachments.some(isVideoAttachment)) return false;
  // Explicit video tasks keep the existing video generation and extension flows.
  if (!selected?.kinds.includes("video_gen")) return true;
  const hasImageMode = selected.kinds.includes("image_edit") || selected.kinds.includes("image_gen");
  return hasImageMode && requestedResponseType(options) !== "video";
}

export function resolveImageContinuationModel(
  selected: ChatModelOption | null,
  models: ChatModelOption[],
  continueImageEdit: boolean,
): ChatModelOption | null {
  if (!continueImageEdit || selected?.kinds.includes("image_edit")) return selected;
  return models.find((model) => model.kinds.includes("image_edit")) ?? selected;
}

export function resolveChatSubmitDecision(
  model: ChatModelOption | null,
  attachments: PendingAttachment[],
  options?: ConversationOptions,
  continueImageEdit = false,
): ChatSubmitDecision {
  const kinds = new Set(model?.kinds ?? []);
  const attachmentCount = attachments.length;
  const imageAttachmentCount = attachments.filter(isImageAttachment).length;
  const mp4AttachmentCount = attachments.filter(isMP4Attachment).length;
  const videoAttachmentCount = attachments.filter(isVideoAttachment).length;
  const nonImageAttachmentCount = attachmentCount - imageAttachmentCount;
  const supportsChat = kinds.size === 0 || kinds.has("chat") || kinds.has("audio");
  const supportsImageGeneration = kinds.has("image_gen");
  const supportsImageEdit = kinds.has("image_edit");
  const supportsVideoGeneration = kinds.has("video_gen");
  const supportsVideoExtension = model?.videoExtension?.enabled === true;
  const baseDecision = {
    attachmentCount,
    imageAttachmentCount,
    nonImageAttachmentCount,
    supportsChat,
    supportsImageGeneration,
    supportsImageEdit,
    supportsVideoGeneration,
    supportsVideoExtension,
  };
  if (continueImageEdit) {
    if (!supportsImageEdit) return buildDecision("image_edit", "image_edit_unsupported", baseDecision);
    if (nonImageAttachmentCount > 0) return buildDecision("image_edit", "image_task_rejects_non_image_attachments", baseDecision);
    return buildDecision("image_edit", null, baseDecision);
  }
  const requestedType = requestedResponseType(options);

  // Video attachments extend the video on models that support it; chat models otherwise receive them as
  // regular attachments (sent natively when the route supports video input, see backend native_input.go).
  if (videoAttachmentCount > 0 && (supportsVideoExtension || !supportsChat)) {
    if (attachmentCount !== 1 || mp4AttachmentCount !== 1) {
      return buildDecision("video_extension", "video_extension_requires_single_mp4", baseDecision);
    }
    if (!supportsVideoExtension) {
      return buildDecision("video_extension", "video_extension_unsupported", baseDecision);
    }
    return buildDecision("video_extension", null, baseDecision);
  }

  if (
    nonImageAttachmentCount > 0 &&
    (supportsImageGeneration || supportsImageEdit || supportsVideoGeneration) &&
    (imageAttachmentCount > 0 || !supportsChat)
  ) {
    if (imageAttachmentCount > 0 && supportsImageEdit) {
      return buildDecision("image_edit", "image_task_rejects_non_image_attachments", baseDecision);
    }
    if (supportsVideoGeneration) {
      return buildDecision("video_generation", "video_task_rejects_non_image_attachments", baseDecision);
    }
    if (supportsImageGeneration) {
      return buildDecision("image_generation", "image_task_rejects_non_image_attachments", baseDecision);
    }
    return buildDecision("chat", "image_task_rejects_non_image_attachments", baseDecision);
  }

  if (imageAttachmentCount > 0) {
    if (requestedType === "video" && supportsVideoGeneration) {
      if (imageAttachmentCount > 1) {
        return buildDecision("video_generation", "video_generation_too_many_images", baseDecision);
      }
      return buildDecision("video_generation", null, baseDecision);
    }
    if (supportsImageEdit) {
      return buildDecision("image_edit", null, baseDecision);
    }
    if (supportsVideoGeneration) {
      if (imageAttachmentCount > 1) {
        return buildDecision("video_generation", "video_generation_too_many_images", baseDecision);
      }
      return buildDecision("video_generation", null, baseDecision);
    }
    if (supportsChat) {
      return buildDecision("chat", null, baseDecision);
    }
    return buildDecision("chat", "image_edit_unsupported", baseDecision);
  }

  if (attachmentCount > 0) {
    if (supportsChat) {
      return buildDecision("chat", null, baseDecision);
    }
    if (supportsImageGeneration) {
      return buildDecision("image_generation", "image_generation_rejects_attachments", baseDecision);
    }
    if (supportsVideoGeneration) {
      return buildDecision("video_generation", "video_task_rejects_non_image_attachments", baseDecision);
    }
    return buildDecision("chat", "model_task_unsupported", baseDecision);
  }

  if (requestedType === "video" && supportsVideoGeneration) {
    return buildDecision("video_generation", null, baseDecision);
  }
  if (requestedType === "image" && supportsImageGeneration) {
    return buildDecision("image_generation", null, baseDecision);
  }
  if (supportsChat) {
    return buildDecision("chat", null, baseDecision);
  }
  if (supportsImageGeneration) {
    return buildDecision("image_generation", null, baseDecision);
  }
  if (supportsVideoGeneration) {
    return buildDecision("video_generation", null, baseDecision);
  }
  if (supportsImageEdit && !supportsChat) {
    return buildDecision("image_edit", "image_edit_input_required", baseDecision);
  }
  if (!supportsChat) {
    return buildDecision("chat", "model_task_unsupported", baseDecision);
  }

  return buildDecision("chat", null, baseDecision);
}

export function isMediaSubmitTask(task: ChatSubmitTask): boolean {
  return task === "image_generation" || task === "image_edit" || task === "video_generation" || task === "video_extension";
}
