import assert from "node:assert/strict";
import test from "node:test";
import * as guards from "../shared/lib/type-guards.ts";
import { loadTypeScriptFixture } from "./typescript-fixture.mjs";

const dependencies = { "@/shared/lib/type-guards": guards };

test("model editing and preset reuse preserve explicit reasoning settings and omit the managed window", async () => {
  const { editableModelCapabilities } = await loadTypeScriptFixture("features/admin/model/capabilities-json.ts", dependencies);
  const rest = { inputModalities: ["text", "image"], defaultOptions: { reasoning_effort: "high" }, reasoning: { levels: ["low", "high"] } };
  for (const key of ["contextWindow", "context_window", "contextWindowTokens", "context_window_tokens"]) {
    const source = { ...rest, [key]: 64000, _deeixContextWindowMode: "auto" };
    assert.deepEqual(JSON.parse(editableModelCapabilities(JSON.stringify(source))), rest);
  }
});

test("More keeps configured reasoning controls and omits read-only parameters", async () => {
  const { parseModelControls, isEditableModelControl } = await loadTypeScriptFixture("entities/model/lib/model-controls.ts", dependencies);
  const select = { type: "select", options: [{ value: "low" }, { value: "high" }], default: "low" };
  const controls = parseModelControls([
    { ...select, id: "reasoning", kind: "reasoning" },
    { ...select, id: "reasoning_effort" },
    { ...select, id: "reasoning.effort" },
    { ...select, id: "reasoning.summary", locked: true },
    { ...select, id: "fixed", options: [{ value: "low" }] },
    { id: "fixed-range", type: "number", min: 1, max: 1, default: "1" },
    { id: "temperature", type: "number", min: 0, max: 2 },
  ]);
  assert.equal(controls[0].kind, "reasoning");
  assert.deepEqual(controls.filter(isEditableModelControl).map((control) => control.id), [
    "reasoning", "reasoning_effort", "reasoning.effort", "temperature",
  ]);
});

test("control reference values are sent only when explicitly selected", async () => {
  const model = await loadTypeScriptFixture("entities/model/lib/model-controls.ts", dependencies);
  const { controlSelectionsForRequest, resolveControlValue, withControlSelections, splitControlSelections } = await loadTypeScriptFixture(
    "features/chat/model/chat-model-controls.ts", { ...dependencies, "@/entities/model": model },
  );
  const [control] = model.parseModelControls([
    { id: "reasoning.effort", type: "select", options: [{ value: "low" }, { value: "high" }], default: "low" },
  ]);
  assert.equal(resolveControlValue(control, {}), null);
  assert.equal(model.modelControlDefaultValue(control), "low");
  assert.equal(controlSelectionsForRequest([control], {}), undefined);
  const choices = { [control.id]: "low" };
  assert.equal(resolveControlValue(control, choices), "low");
  const options = { temperature: 0.5 };
  const envelope = withControlSelections(options, controlSelectionsForRequest([control], choices));
  assert.deepEqual(splitControlSelections(envelope), { options, controls: choices });
});
