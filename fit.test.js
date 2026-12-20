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
