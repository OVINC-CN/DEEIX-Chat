import assert from "node:assert/strict";
import test from "node:test";
import * as guards from "../shared/lib/type-guards.ts";
import { loadTypeScriptFixture } from "./typescript-fixture.mjs";

const guardDependencies = { "@/shared/lib/type-guards": guards };
const optionsModel = await loadTypeScriptFixture("features/chat/model/conversation-options.ts", guardDependencies);
const modelControls = await loadTypeScriptFixture("entities/model/lib/model-controls.ts", guardDependencies);
const controlOptions = await loadTypeScriptFixture("features/chat/model/chat-model-controls.ts", {
  ...guardDependencies, "@/entities/model": modelControls,
});
const optionDependencies = { "@/features/chat/model/conversation-options": optionsModel };
const sharedReact = { useCallback: (callback) => callback };
const alpha = { platformModelName: "alpha:chat", kinds: ["chat"], defaultOptions: { temperature: 0.5 } };
const beta = { platformModelName: "beta", kinds: ["chat"], defaultOptions: { temperature: 0.7 } };
const alphaStorageKey = "deeix-chat:chat-model-options:alpha%3Achat";
const betaStorageKey = "deeix-chat:chat-model-options:beta";

function useTestStorage(t) {
  const entries = new Map();
  globalThis.window = Object.assign(new EventTarget(), {
    localStorage: {
      getItem: (key) => entries.get(key) ?? null,
      setItem: (key, raw) => entries.set(key, raw),
      removeItem: (key) => entries.delete(key),
    },
  });
  t.after(() => { delete globalThis.window; });
  return entries;
}

async function loadModelOptionState() {
  const cache = await loadTypeScriptFixture("features/chat/model/chat-model-options-cache.ts", optionDependencies);
  const { useChatModelOptionState: readModelState } = await loadTypeScriptFixture("features/chat/hooks/use-chat-model-option-state.ts", {
    ...optionDependencies,
    "@/features/chat/model/chat-model-options-cache": cache,
    react: { ...sharedReact, useSyncExternalStore: (_subscribe, getSnapshot) => getSnapshot() },
  });
  return (selectedModel) => readModelState({ selectedModel });
}

async function loadChatSubmissionPlan() {
  const task = await loadTypeScriptFixture("features/chat/model/chat-task.ts", guardDependencies);
  const messageSubmit = await loadTypeScriptFixture("features/chat/model/message-submit.ts");
  const branching = await loadTypeScriptFixture("features/chat/model/message-submit-branching.ts", {
    "@/features/chat/model/chat-thread": { toBranchKey: assert.fail },
    "@/features/chat/model/message-submit": messageSubmit,
    "@/shared/lib/secure-id": { createSecureUUID: () => "run" },
  });
  const { planChatSubmission } = await loadTypeScriptFixture("features/chat/model/message-submit-plan.ts", {
    ...optionDependencies,
    "@/features/chat/model/chat-model-controls": controlOptions,
    "@/features/chat/model/chat-task": task,
    "@/features/chat/model/message-submit": messageSubmit,
    "@/features/chat/model/message-submit-branching": branching,
    "@/features/chat/model/message-submit-media": { resolveImageLoadingAspectRatio: assert.fail },
  });
  return (state, model, conversation = "new") => planChatSubmission({
    content: "Hello", currentAttachments: [], attachmentFallbackContent: "", uploading: false,
    maxFilesPerMessage: 1, modelOptions: [alpha, beta], selectedPlatformModelName: model.platformModelName,
    options: controlOptions.withControlSelections(state(model).options, undefined),
    htmlVisualPromptEnabled: false, visibleConversationScopeKey: conversation,
    visibleBranchScopePath: [], visibleMessages: [], combinedMessages: [], activeStreams: [],
  });
}

test("saved parameters follow their model across switches, new conversations, and reloads", async (t) => {
  const storage = useTestStorage(t);
  storage.set(alphaStorageKey, JSON.stringify({ temperature: 0.2 }));
  const state = await loadModelOptionState();
  const submit = await loadChatSubmissionPlan();
  assert.deepEqual(state(alpha).options, { temperature: 0.2 });
  assert.equal(state(beta).options, null);
  assert.equal(controlOptions.splitControlSelections(submit(state, beta).plan.sanitizedOptions).options, undefined);
  state(beta).setModelOptions({ temperature: 0.9, top_p: 0.8 });
  const editAlpha = state(alpha).setModelOptions;
  editAlpha((current) => ({ ...current, top_p: 0.6 }));
  editAlpha((current) => ({ ...current, max_tokens: 512 }));

  for (const [model, temperature] of [[alpha, 0.2], [beta, 0.9], [alpha, 0.2]]) {
    assert.equal(state(model).options.temperature, temperature);
    const result = submit(state, model, "existing");
    assert.equal(result.plan.platformModelName, model.platformModelName);
    assert.deepEqual(controlOptions.splitControlSelections(result.plan.sanitizedOptions).options, state(model).options);
  }
  assert.deepEqual(controlOptions.splitControlSelections(submit(state, alpha).plan.sanitizedOptions).options, {
    temperature: 0.2, top_p: 0.6, max_tokens: 512,
  });
  const reloaded = await loadModelOptionState();
  assert.deepEqual(controlOptions.splitControlSelections(submit(reloaded, beta).plan.sanitizedOptions).options, {
    temperature: 0.9, top_p: 0.8,
  });
  assert.deepEqual(reloaded(alpha).options, state(alpha).options);
});

test("an explicit empty configuration survives reload until the user restores defaults", async (t) => {
  const storage = useTestStorage(t);
  const state = await loadModelOptionState();
  const submit = await loadChatSubmissionPlan();
  state(alpha).setModelOptions({ temperature: 0.5 });
  state(beta).setModelOptions({ temperature: 0.9 });
  assert.deepEqual(controlOptions.splitControlSelections(submit(state, alpha).plan.sanitizedOptions).options, { temperature: 0.5 });

  state(alpha).setModelOptions({});
  const reloaded = await loadModelOptionState();
  assert.deepEqual(reloaded(alpha).options, {});
  assert.deepEqual(controlOptions.splitControlSelections(submit(reloaded, alpha).plan.sanitizedOptions).options, {});

  state(alpha).setModelOptions(null);
  assert.equal(storage.has(alphaStorageKey), false);
  assert.equal(storage.get(betaStorageKey), '{"temperature":0.9}');
  assert.equal(controlOptions.splitControlSelections(submit(state, alpha).plan.sanitizedOptions).options, undefined);
});

test("deleting an aspect ratio omits it from overrides and submitted options", async (t) => {
  const storage = useTestStorage(t);
  storage.set(alphaStorageKey, JSON.stringify({
    aspectRatio: "", generationConfig: { imageConfig: { aspectRatio: " ", imageSize: "1K" } },
    response_format: { aspect_ratio: "" }, text: { prefix: "" },
  }));
  const state = await loadModelOptionState();
  const submit = await loadChatSubmissionPlan();
  const expected = { generationConfig: { imageConfig: { imageSize: "1K" } }, text: { prefix: "" } };
  assert.deepEqual(state(alpha).options, expected);
  assert.deepEqual(controlOptions.splitControlSelections(submit(state, alpha).plan.sanitizedOptions).options, expected);

  const path = ["generationConfig", "imageConfig", "aspectRatio"];
  const changed = optionsModel.setVisualOptionAtPath(expected, path, "16:9");
  assert.equal(optionsModel.getOptionAtPath(changed, path), "16:9");
  const removed = optionsModel.setVisualOptionAtPath(changed, path, "");
  assert.deepEqual(removed, expected);
  state(alpha).setModelOptions(removed);
  assert.deepEqual(JSON.parse(storage.get(alphaStorageKey)), expected);
  assert.deepEqual(optionsModel.setVisualOptionAtPath({ temperature: 0.5 }, ["temperature"], null), {});

  const withDefaultRatio = { ...alpha, defaultOptions: { aspectRatio: "16:9" } };
  const cleared = optionsModel.setVisualOptionAtPath(withDefaultRatio.defaultOptions, ["aspectRatio"], "");
  state(withDefaultRatio).setModelOptions(cleared);
  assert.deepEqual(state(withDefaultRatio).options, {});
  assert.deepEqual(controlOptions.splitControlSelections(submit(state, withDefaultRatio).plan.sanitizedOptions).options, {});
});

test("clearing a media control removes the selected field and keeps sibling parameters", async () => {
  const model = await loadTypeScriptFixture("entities/model/lib/model-controls.ts", guardDependencies);
  const { modelControlsFromOptionControls, applyOptionControlValue } = await loadTypeScriptFixture(
    "features/chat/model/chat-option-controls.ts", { ...optionDependencies, "@/entities/model": model },
  );
  const [ratio] = modelControlsFromOptionControls(
    [{ path: "generationConfig.imageConfig.aspectRatio", type: "select", options: ["16:9", "1:1"] }],
    { generationConfig: { imageConfig: { aspectRatio: "16:9" } } },
  );
  assert.equal(ratio.default, "16:9");
  const userOptions = { generationConfig: { imageConfig: { imageSize: "8K", task: "upscale" } } };
  const selected = applyOptionControlValue(userOptions, ratio, "16:9");
  assert.deepEqual(selected.generationConfig.imageConfig, { imageSize: "8K", task: "upscale", aspectRatio: "16:9" });
  assert.deepEqual(applyOptionControlValue(selected, ratio, null), userOptions);
  const modelDefaults = { ...selected, candidate_count: 1 };
  const visualDraft = optionsModel.setVisualOptionAtPath(modelDefaults, ["generationConfig", "imageConfig", "imageSize"], "4K");
  assert.deepEqual(visualDraft, {
    candidate_count: 1,
    generationConfig: { imageConfig: { aspectRatio: "16:9", imageSize: "4K", task: "upscale" } },
  });
});

test("visual selects handle partial and custom JSON values without committing an empty selection", async () => {
  const { resolveVisualSelectValue } = await loadTypeScriptFixture(
    "features/chat/model/chat-option-controls.ts", { ...optionDependencies, "@/entities/model": modelControls },
  );
  const choices = ["1K", "2K", "4K"];
  for (const draft of ["1K", "", "4", "4K", "8K"]) {
    const selected = resolveVisualSelectValue(draft, choices);
    assert.equal(selected, choices.includes(draft) ? draft : "");
    assert.equal(resolveVisualSelectValue(selected, choices), selected);
  }
  assert.equal(resolveVisualSelectValue(undefined, choices), "");
  assert.equal(resolveVisualSelectValue(0, ["0", "1"]), "0");
});
