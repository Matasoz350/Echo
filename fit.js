"use strict";
// Catalog sizes are decimal bytes. Hardware APIs report raw bytes.
// A short text chat still needs space for context, buffers and runtime state.
function modelFit(pc, size, installed = false) {
  const result = (level, label, why) => ({ level, label, why });
  if (!size || !/^\d+(?:\.\d+)?[GM]B$/.test(size))
    return result(
      "unknown",
      "Unknown size",
      "This version has no catalog size. Its memory and storage needs are unknown.",
    );
  if (!pc)
    return result(
      "unknown",
      "Not rated",
      "Hardware information is unavailable.",
    );
  const bytes = parseFloat(size) * (size.endsWith("GB") ? 1e9 : 1e6);
  const GiB = 2 ** 30;
  const drive = pc.Drives.find((v) => v.Drive === pc.ModelDrive);
  if (!installed && drive?.Known && drive.Free < bytes)
    return result(
      "poor",
      "Low storage",
      drive.Drive +
        " has only " +
        (drive.Free / 1e9).toFixed(1) +
        " GB free for this download.",
    );
  const gpu = pc.GPUs.reduce((best, g) => (g.VRAM > best.VRAM ? g : best), {
    VRAM: 0,
  });
  const need = bytes * 1.12 + GiB;
  const estimate =
    "Estimated memory for a short chat is " +
    (need / GiB).toFixed(1) +
    " GiB. ";
  const video = Math.max(0, gpu.VRAM - GiB);
  const ram = Math.max(0, pc.RAM - 3 * GiB);
  if (!pc.RAM)
    return result(
      "unknown",
      "Not rated",
      estimate + "Windows did not report system memory.",
    );
  if (need > ram + video) {
    if (!pc.GPUs.length)
      return result(
        "unknown",
        "Check GPU",
        estimate +
          "System RAM alone may be insufficient. No GPU information was available.",
      );
    return result(
      "poor",
      "Low memory",
      estimate +
        "This exceeds the estimated usable RAM and dedicated GPU memory combined.",
    );
  }
  if (!installed && !drive?.Known)
    return result(
      "unknown",
      "Check storage",
      estimate + "Free space on the Ollama model drive is unknown.",
    );
  if (!installed && drive.Free < bytes * 1.05 + GiB)
    return result(
      "fair",
      "Tight storage",
      estimate + "The model may leave too little room for temporary files.",
    );
  if (need <= video && pc.Available >= 2 * GiB && gpu.Vendor === 0x10de) {
    return result(
      "good",
      "Good fit",
      estimate +
        "It should fit in dedicated NVIDIA memory with room left over. GPU acceleration and speed depend on your drivers and Ollama.",
    );
  }
  if (Math.max(0, pc.Available - GiB) + video < need || pc.Available < 2 * GiB)
    return result(
      "fair",
      "Tight memory",
      estimate +
        "Close other apps or choose a smaller version to reduce memory pressure.",
    );
  if (need <= video)
    return result(
      "fair",
      "Check GPU",
      estimate +
        "Dedicated memory looks sufficient. Ollama support for this adapter is unverified.",
    );
  return result(
    "fair",
    "May run slowly",
    estimate +
      "Expect some or all processing on the CPU. Performance depends on GPU support and free RAM.",
  );
}
if (typeof module !== "undefined") module.exports = modelFit;

// These are relative size tiers, not benchmark results.
function basicTag(tag) {
  return /^(?:e?\d+(?:\.\d+)?[mb]|latest|mini|scout|128x17b|8x7b|v1)$/.test(
    tag,
  );
}
function versionTier(tag) {
  const named = {
    latest: "Standard",
    mini: "Fast",
    scout: "Scout",
    "128x17b": "Maverick",
    "8x7b": "Advanced",
    v1: "Standard",
  };
  if (Object.hasOwn(named, tag)) return named[tag];
  const match = /^e?(\d+(?:\.\d+)?)([mb])(?:-|$)/.exec(tag);
  if (!match) return "";
  const count = Number(match[1]) / (match[2] === "m" ? 1000 : 1);
  return count <= 2
    ? "Ultra Fast"
    : count <= 5
      ? "Fast"
      : count <= 16
        ? "Balanced"
        : count < 31
          ? "Advanced"
          : "Maximum Quality";
}
function versionName(tag) {
  const kind = versionTier(tag);
  if (!kind) return tag;
  const code =
    basicTag(tag) && !/^v|^mini|^latest|^scout/.test(tag)
      ? tag.toUpperCase()
      : tag;
  return kind + " · " + code;
}
function recommendVersion(entries, pc, installed) {
  if (!pc) return null;
  const candidates = entries
    .filter((e) => basicTag(e.tag) && e.size)
    .map((e) => ({
      ...e,
      fit: modelFit(pc, e.size, installed.includes(e.id)),
      bytes: parseFloat(e.size) * (e.size.endsWith("GB") ? 1e9 : 1e6),
    }))
    .sort((a, b) => a.bytes - b.bytes);
  // Prefer the largest standard build with GPU headroom. Otherwise favor
  // the lightest viable CPU option and keep its yellow warning visible.
  const good = candidates.filter((e) => e.fit.level === "good").at(-1);
  if (good) return good;
  return (
    candidates.find(
      (e) =>
        e.fit.level === "fair" &&
        e.bytes * 1.12 + 2 * 2 ** 30 <= pc.Available &&
        (installed.includes(e.id) ||
          pc.Drives.some(
            (d) =>
              d.Drive === pc.ModelDrive &&
              d.Known &&
              d.Free >= e.bytes * 1.05 + 2 ** 30,
          )),
    ) || null
  );
}
if (typeof module !== "undefined")
  Object.assign(module.exports, {
    basicTag,
    versionTier,
    versionName,
    recommendVersion,
  });
