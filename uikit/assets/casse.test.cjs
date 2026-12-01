// Tests du kit JS (node --test). Hors DOM : traduction et pont factice.
const test = require("node:test");
const assert = require("node:assert");
globalThis.__casseMock = async (method, args) => ({ method, args });
const Casse = require("./casse.js");

test("traduction avec interpolation et repli sur la clé", () => {
  Casse._setMessages({ "a": "Enregistré : %s (%d)", "b": "100%%" });
  assert.strictEqual(Casse.t("a", "x.pdf", 3), "Enregistré : x.pdf (3)");
  assert.strictEqual(Casse.t("b"), "100%");
  assert.strictEqual(Casse.t("inconnue"), "inconnue");
});

test("pont factice", async () => {
  assert.strictEqual(Casse.transport(), "mock");
  const r = await Casse.call("echo", { x: 1 });
  assert.deepStrictEqual(r, { method: "echo", args: { x: 1 } });
});

test("événements locaux", () => {
  let got = null;
  Casse.on("evt", (d) => { got = d; });
  Casse._emit("evt", 42);
  assert.strictEqual(got, 42);
});
