const test = require("node:test");
const assert = require("node:assert/strict");
const fit = require("./fit.js");
const G = 2 ** 30;
const pc = {
  RAM: 32 * G,
  Available: 20 * G,
  GPUs: [
    { VRAM: G / 2, Vendor: 0x8086 },
    { VRAM: 12 * G, Vendor: 0x10de },
  ],
  ModelDrive: "D:",
  Drives: [
    { Drive: "C:", Free: G, Known: true },
    { Drive: "D:", Free: 500e9, Known: true },
  ],
};
test("fit follows version and largest dedicated adapter", () => {
  for (const [size, expected] of [
    ["950MB", "good"],
    ["5.2GB", "good"],
    ["20GB", "fair"],
    ["43GB", "poor"],
    ["", "unknown"],
  ])
    assert.equal(fit(pc, size).level, expected);
  assert.equal(
    fit({ ...pc, GPUs: [{ VRAM: 8 * G }, { VRAM: 8 * G }] }, "43GB").level,
    "poor",
  );
});
test("check the model drive before downloading but skip disk for installed models", () => {
  const low = { ...pc, ModelDrive: "C:" };
  assert.equal(fit(low, "5.2GB").label, "Low storage");
  assert.equal(fit(low, "5.2GB", true).level, "good");
  assert.equal(fit({ ...pc, ModelDrive: "Z:" }, "5.2GB").level, "unknown");
});
test("uncertain hardware and memory pressure never get green", () => {
  for (const patch of [
    { RAM: 0 },
    { GPUs: [] },
    { Available: G },
    { GPUs: [{ Vendor: 0x1002, VRAM: 24 * G }] },
  ])
    assert.notEqual(fit({ ...pc, ...patch }, "5.2GB").level, "good");
  assert.equal(fit(null, "2GB").level, "unknown");
});
const catalog = require("./catalog.json");
const versions = (key) =>
  Object.entries(catalog[key]).map(([tag, size]) => ({
    id: key + ":" + tag,
    tag,
    size,
  }));
test("every family has a basic version, including the five Gemma tiers", () => {
  for (const family of Object.keys(catalog))
    assert.ok(
      versions(family).some((e) => fit.basicTag(e.tag)),
      family,
    );
  const tiers = versions("gemma4")
    .filter((e) => fit.basicTag(e.tag))
    .map((e) => fit.versionName(e.tag));
  assert.deepEqual(
    tiers.sort(),
    [
      "Ultra Fast · E2B",
      "Fast · E4B",
      "Balanced · 12B",
      "Advanced · 26B",
      "Maximum Quality · 31B",
    ].sort(),
  );
});
test("recommendation follows the machine and does not reward large precision variants", () => {
  const pick = (hardware) =>
    fit.recommendVersion(versions("gemma4"), hardware, [])?.tag;
  assert.equal(pick(pc), "12b");
  assert.equal(pick({ ...pc, GPUs: [{ Vendor: 0x10de, VRAM: 8 * G }] }), "e2b");
  assert.equal(pick({ ...pc, GPUs: [] }), "e2b");
  assert.equal(
    pick({ ...pc, GPUs: [{ Vendor: 0x10de, VRAM: 48 * G }] }),
    "31b",
  );
  assert.equal(pick({ ...pc, ModelDrive: "C:" }), undefined);
  assert.equal(pick(null), undefined);
});
