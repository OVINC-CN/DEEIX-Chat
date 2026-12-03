import assert from "node:assert/strict";
import test from "node:test";
import { loadTypeScriptFixture } from "./typescript-fixture.mjs";

const task = await loadTypeScriptFixture("features/chat/model/chat-task.ts", {
  "@/shared/lib/type-guards": { isRecord: (value) => typeof value === "object" && value !== null },
});
const creator = { platformModelName: "creator", kinds: ["image_gen"] };
const editor = { platformModelName: "editor", kinds: ["image_edit", "video_gen"] };
const image = { fileID: "image1", kind: "image", mimeType: "image/png" };
const videoOptions = { response_format: { type: "video" } };

test("clicking edit creates a conversation with only the clicked image even when the old composer is full", async () => {
  const calls = [];
  const { useChatMediaAttachmentActions } = await loadTypeScriptFixture("features/chat/hooks/use-chat-media-attachment-actions.ts", {
    "next/navigation": { useRouter: () => ({ push: (path) => calls.push(path) }) },
    "next-intl": { useTranslations: () => (key) => key },
    react: { useCallback: (fn) => fn, useRef: (current) => ({ current }) },
    sonner: { toast: { error: assert.fail } },
    "@/features/chat/model/message-submit": { toPendingAttachment: (file) => ({ ...file }) },
  });
  const actions = useChatMediaAttachmentActions({
    attachments: [{ fileID: "old-draft" }], maxFilesPerMessage: 1,
    selectedModel: creator, selectedPlatformModelName: "creator", modelOptions: [creator, editor],
    prependNewConversation: async (model) => { calls.push(model); return { publicID: "new" }; },
    seedImageEdit: (id, attachment) => calls.push([id, attachment]),
    setAttachments: () => assert.fail("the source composer was modified"),
  });
  await actions.onEditGeneratedImageAttachment(image, "creator");
  assert.deepEqual(calls, ["editor", ["new", { ...image, imageEditSource: true }], "/chat?conversation_id=new"]);
  assert.equal(task.shouldContinueImageEdit(false, editor, [calls[1][1]], videoOptions), true);
});

test("a text follow-up to a generated image uses the edit endpoint and an edit-capable model", () => {
  const history = [{ role: "assistant", status: "success", contentType: "image", attachments: [image] }];
  const continuing = task.shouldContinueImageEdit(task.hasGeneratedImage(history), creator, [], {});
  const model = task.resolveImageContinuationModel(creator, [creator, editor], continuing);
  assert.equal(model, editor);
  const decision = task.resolveChatSubmitDecision(model, [], {}, continuing);
  assert.equal(decision.task, "image_edit");
  assert.equal(decision.blockedReason, null);
  assert.equal(task.resolveChatSubmitDecision(creator, [], {}, false).task, "image_generation");
  assert.equal(task.hasGeneratedImage([{ ...history[0], role: "user" }]), false);
  assert.equal(task.hasGeneratedImage([{ ...history[0], status: "error" }]), false);
  assert.equal(task.shouldContinueImageEdit(true, editor, [], videoOptions), false);
});
