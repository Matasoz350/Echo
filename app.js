"use strict";
const $ = (q) => document.querySelector(q);
const catalog = JSON.parse($("#catalog").textContent);
const names = {
  deepseek: "DeepSeek",
  qwen: "Qwen",
  gemma: "Gemma",
  llama: "Llama",
  gpt: "GPT",
  mistral: "Mistral",
  phi: "Phi",
  codellama: "Code Llama",
  codegemma: "CodeGemma",
  smollm: "SmolLM",
  tinyllama: "TinyLlama",
  olmo: "OLMo",
  qwq: "QwQ",
  glm: "GLM",
};
const providers = [
  [/^deepseek/, "DeepSeek", "deepseek"],
  [/^gpt/, "OpenAI", "openai"],
  [/^qwen|^qwq/, "Alibaba", "qwen"],
  [/^smallthinker/, "Qwen based", "qwen"],
  [/gemma/, "Google", "gemma"],
  [/^gemini/, "Google", "gemini"],
  [/^tinyllama/, "Llama architecture", "meta"],
  [/llama/, "Meta", "meta"],
  [/mistral|ministral|magistral|mixtral|devstral/, "Mistral AI", "mistral"],
  [/^phi/, "Microsoft", "microsoft"],
  [/granite/, "IBM", "ibm"],
  [/^olmo/, "Ai2", "ai2"],
  [/^glm/, "Z.ai", "zai"],
  [/^falcon/, "TII", "tii"],
  [/^smollm/, "Hugging Face", "huggingface"],
  [/hermes/, "Nous Research", "nousresearch"],
];
function brand(key) {
  return (
    providers.find(([re]) => re.test(key.toLowerCase())) || [
      null,
      "Ollama",
      "ollama",
    ]
  );
}
function logo(container, model) {
  const ns = "http://www.w3.org/2000/svg",
    svg = document.createElementNS(ns, "svg"),
    use = document.createElementNS(ns, "use");
  use.setAttribute("href", model ? "#logo-" + brand(model)[2] : "#mark");
  svg.setAttribute("aria-hidden", "true");
  svg.append(use);
  container.replaceChildren(svg);
}
function friendlyModel(id) {
  const [key, tag] = id.split(":");
  return tag && basicTag(tag) ? title(key) + " · " + versionName(tag) : id;
}
function showModel() {
  const active = models.includes(chat.Model) ? chat.Model : "";
  $("#modelLogo").hidden = library || !active;
  logo($("#modelLogo"), active);
  logo($("#heroIcon"), active);
  $("#welcome h1").textContent = active ? title(active.split(":")[0]) : "Echo";
  $("#welcome p").textContent = !online
    ? "Start Ollama to connect."
    : active
      ? versionName(active.split(":")[1] || active)
      : "Choose a local model to get started.";
}
function title(key) {
  if (key === "smallthinker") return "SmallThinker";
  if (key === "deepseek-r1") return "DeepSeek R1";
  if (key === "gpt-oss") return "GPT-OSS";
  return key
    .split("-")
    .map((word) =>
      word.replace(
        /^([a-z]+)(.*)$/,
        (_, base, num) =>
          (names[base] || base[0].toUpperCase() + base.slice(1)) +
          (num ? " " + num : ""),
      ),
    )
    .join(" ");
}
const kindOf = (k) =>
  /coder|codellama|codegemma|granite-code|devstral/.test(k)
    ? "Coding"
    : /deepseek-r1|gpt-oss|reasoning|qwq|thinker|magistral/.test(k)
      ? "Reasoning"
      : "General";
let filter = "All",
  chosen = {},
  pending = "";
const compact = (s) => s.toLowerCase().replace(/[-_. :]/g, "");
const GB = (s) => parseFloat(s) / (s.endsWith("MB") ? 1000 : 1);
let hardware = null;
const memory = (n) => (n / 2 ** 30).toFixed(1) + " GiB";
function rating(element, size, ready = false, explain = false) {
  const fit = modelFit(hardware, size, ready);
  element.className = "rating " + fit.level;
  element.textContent = fit.label;
  element.title = fit.why;
  if (explain) add(element, "span", fit.why);
}
function refreshHardware() {
  $("#rescan").disabled = true;
  $("#pcSummary").textContent = "Checking hardware…";
  scanHardware().catch(() => window.setHardware(null));
}
window.setHardware = (pc) => {
  hardware = pc;
  $("#rescan").disabled = false;
  const list = $("#specs");
  list.replaceChildren();
  const pair = (label, text) => {
    add(list, "dt", label);
    add(list, "dd", text);
  };
  $("#pcSummary").textContent = "This PC";
  if (pc) {
    const gpu = pc.GPUs.reduce((best, g) => (g.VRAM > best.VRAM ? g : best), {
      VRAM: 0,
    });
    const drive = pc.Drives.find((d) => d.Drive === pc.ModelDrive);
    const summary = [
      pc.RAM ? memory(pc.RAM) + " RAM" : "",
      gpu.VRAM ? memory(gpu.VRAM) + " VRAM" : "",
      drive?.Known ? (drive.Free / 1e9).toFixed(0) + " GB free" : "",
    ].filter(Boolean);
    $("#pcSummary").textContent = ["This PC", ...summary].join("   ·   ");
    pair(
      "CPU",
      (pc.CPU || "Unknown") + " · " + pc.Threads + " logical processors",
    );
    pair(
      "Memory",
      pc.RAM
        ? memory(pc.RAM) + " total · " + memory(pc.Available) + " available"
        : "Unknown",
    );
    if (!pc.GPUs.length) pair("GPU", "Not detected");
    for (const g of pc.GPUs)
      pair("GPU", g.Name + " · " + memory(g.VRAM) + " dedicated");
    for (const d of pc.Drives)
      pair(
        d.Drive + (d.Media ? " " + d.Media : ""),
        (d.Known
          ? (d.Free / 1e9).toFixed(1) +
            " GB free of " +
            (d.Total / 1e9).toFixed(1) +
            " GB"
          : "Capacity unavailable") +
          (d.Drive === pc.ModelDrive ? " · Model drive" : ""),
      );
    if (!drive) pair("Model drive", "Unknown");
    pair("Display", Math.round(window.devicePixelRatio * 100) + "% scale");
  } else pair("Status", "Windows hardware details unavailable.");
  if (library) renderLibrary();
};
$("#rescan").onclick = refreshHardware;

function download(id, size) {
  rating($("#decision"), size, false, true);
  const dialog = $("dialog");
  $("dialog h2").textContent = "Download " + friendlyModel(id) + "?";
  $("dialog p").textContent =
    (size
      ? "About " + size.replace(/([GM]B)/, " $1") + " of disk space. "
      : "This tag is outside the catalog. Its download size and availability are unknown. ") +
    (size && GB(size) > 10
      ? "Large models may need more memory than your PC has. "
      : "") +
    "Ollama will save this model on your PC.";
  $("#dismiss").onclick = () => dialog.close();
  $("#approve").onclick = () => {
    dialog.close();
    pending = id;
    start("pull", { Model: id });
  };
  dialog.showModal();
}
function renderLibrary() {
  const cards = $("#cards");
  cards.replaceChildren();
  const raw = $("#search").value.trim().toLowerCase(),
    q = compact(raw);
  const limit = Number($("#size").value);
  const advanced = $("#advanced").checked;
  let total = 0,
    families = 0;
  const grouped = { ...catalog };
  for (const id of models) {
    const split = id.lastIndexOf(":");
    const family = split < 0 ? id : id.slice(0, split),
      tag = split < 0 ? "" : id.slice(split + 1);
    if (!Object.hasOwn(grouped, family)) grouped[family] = {};
    if (!Object.hasOwn(grouped[family], tag))
      grouped[family] = { ...grouped[family], [tag]: "" };
  }
  for (const [key, tags] of Object.entries(grouped)) {
    const category = kindOf(key);
    if (filter !== "All" && filter !== "Installed" && category !== filter)
      continue;
    const [, provider] = brand(key);
    const label = title(key);
    const available = Object.entries(tags)
      .map(([tag, size]) => ({ id: key + (tag ? ":" + tag : ""), tag, size }))
      .filter(
        ({ id, size }) =>
          (filter !== "Installed" || models.includes(id)) &&
          (limit === 99999 || (size && GB(size) <= limit)) &&
          [
            id,
            label,
            provider,
            category,
            versionTier(id.slice(key.length + 1)),
          ].some((x) => compact(x).includes(q)),
      );
    const recommendation = recommendVersion(available, hardware, models);
    const entries = available.filter(
      ({ tag, id }) =>
        advanced || basicTag(tag) || models.includes(id) || raw === id,
    );
    if (!entries.length) continue;
    if (!advanced)
      entries.sort(
        (a, b) => (GB(a.size) || Infinity) - (GB(b.size) || Infinity),
      );
    total += entries.length;
    families++;
    const card = add(cards, "div", "", "card"),
      top = add(card, "div", "", "row");
    logo(add(top, "div", "", "tile"), key);
    const info = add(top, "div");
    add(info, "b", label);
    add(
      info,
      "div",
      provider +
        " · " +
        category +
        " · " +
        entries.length +
        (entries.length === 1 ? " version" : " versions"),
      "meta",
    );
    const badge = add(info, "span");
    const hint = add(info, "div", "", "suggestion");
    const row = add(card, "div", "", "row"),
      sel = add(row, "select"),
      btn = add(row, "button");
    sel.ariaLabel = label + " version";
    for (const { id, tag, size } of entries) {
      const opt = add(
        sel,
        "option",
        (id === recommendation?.id ? "★ " : "") +
          (versionName(tag) || id) +
          (size ? " · " + size.replace(/([GM]B)$/, " $1") : "") +
          (models.includes(id) ? " ✓" : ""),
      );
      opt.value = id;
    }
    sel.value =
      entries.find((x) => x.id === raw)?.id ||
      entries.find((x) => x.id === chosen[key])?.id ||
      entries.find((x) => models.includes(x.id))?.id ||
      recommendation?.id ||
      entries[0].id;
    const update = () => {
      const id = sel.value,
        ready = models.includes(id);
      rating(badge, entries.find((x) => x.id === id).size, ready);
      hint.hidden = !recommendation;
      if (recommendation) {
        hint.textContent =
          recommendation.id === id
            ? "★ Recommended for this PC"
            : "★ Suggested · " + versionName(recommendation.tag);
        hint.title = recommendation.fit.why;
      }
      sel.title = id;
      btn.textContent = ready ? "Chat" : "Download";
      btn.disabled = !!job || !online;
      btn.onclick = () =>
        ready
          ? openChat({ ...fresh(), Model: id })
          : download(id, entries.find((x) => x.id === id).size);
    };
    sel.onchange = () => {
      chosen[key] = sel.value;
      update();
    };
    update();
  }
  $("#count").textContent =
    total +
    " " +
    (total === 1 ? "version" : "versions") +
    " in " +
    families +
    " " +
    (families === 1 ? "family" : "families") +
    " · Local models";
  if (!total) {
    const valid =
      /^[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*:[a-z0-9][a-z0-9_-]*(\.[a-z0-9_-]+)*$/.test(
        raw,
      ) &&
      raw.length <= 160 &&
      !raw.includes("cloud");
    const custom = valid && filter === "All" && limit === 99999;
    const msg = add(cards, "div", "", "card");
    add(msg, "b", custom ? raw : "No matches");
    add(
      msg,
      "p",
      custom
        ? "Check that this is a local chat model in the official Ollama library."
        : filter !== "All" || limit !== 99999
          ? "Try All and reset the size filter."
          : /chatgpt|gemini/.test(q)
            ? "Echo uses local models. Search for GPT-OSS from OpenAI or Gemma from Google."
            : advanced
              ? "Try a family name or an exact Ollama tag like qwen3:8b."
              : "Try Advanced versions for technical tags, or enter an exact tag like qwen3:8b.",
    );
    if (custom) {
      const b = add(msg, "button", "Download by tag");
      b.disabled = !!job || !online;
      b.onclick = () => download(raw, "");
    }
  }
}
for (const label of ["All", "General", "Coding", "Reasoning", "Installed"]) {
  const b = add(
    $("#filters"),
    "button",
    label,
    label === "All" ? "current" : "",
  );
  b.onclick = () => {
    filter = label;
    $("#filters .current").classList.remove("current");
    b.classList.add("current");
    renderLibrary();
  };
}
$("#advanced").onchange = renderLibrary;
$("#search").oninput = $("#size").onchange = renderLibrary;
$("#toggle").onclick = () => {
  $("aside").hidden = !$("aside").hidden;
  render();
};
let chats = [],
  models = [],
  job = "",
  online = false,
  library = false,
  reply = null;
const fresh = () => ({
  ID: crypto.randomUUID?.() || String(Date.now()),
  Model: models[0] || "",
  Messages: [],
});
let chat = fresh();
function add(parent, tag, text = "", cls = "") {
  const e = document.createElement(tag);
  e.textContent = text;
  e.className = cls;
  parent.append(e);
  return e;
}
function warn(msg, setup = false) {
  const box = $("#notice");
  box.hidden = !msg;
  box.textContent = msg || "";
  if (setup)
    add(box, "button", "Get Ollama ↗").onclick = () => getOllama().catch(warn);
}
function render() {
  const busy = !!job;
  $("#library").classList.toggle("current", library);
  $("#new").classList.toggle("current", !library && !chat.Messages.length);
  $("#back").hidden = !library;
  $("#back").disabled = busy;
  $("#transfer").hidden = job !== "pull";
  $("#transfer b").textContent = pending;
  $("#state").textContent =
    job === "scan"
      ? "Checking…"
      : online
        ? "Ollama connected"
        : "Ollama offline";
  $("#state").className = online ? "live" : "";

  $("#chat").hidden = library;
  $("#models").hidden = !library;
  $("#feed").hidden = !chat.Messages.length;
  $("#welcome").hidden = !!chat.Messages.length;
  if (models.length && !models.includes(chat.Model)) chat.Model = models[0];
  showModel();
  $("#browse").hidden = !!models.length && !$("aside").hidden;
  $("#compose").hidden = !models.length || !online;
  $("#delete").hidden = library || !chat.Messages.length;
  for (const id of ["delete", "refresh", "library", "new", "browse"])
    $("#" + id).disabled = busy;
  const sel = $("#active");
  sel.hidden = library || !models.length;
  sel.disabled = busy;
  sel.replaceChildren();
  for (const name of models)
    add(sel, "option", friendlyModel(name)).value = name;
  sel.value = chat.Model;
  $("#send").textContent = job === "chat" ? "■" : "↑";
  $("#send").ariaLabel = job === "chat" ? "Stop response" : "Send message";
  $("#send").disabled = busy && job !== "chat";
  $("#cancel").hidden = job !== "pull";
  const nav = $("nav");
  nav.replaceChildren();
  if (!chats.length) add(nav, "p", "No conversations yet", "fine");
  for (const c of chats) {
    const b = add(
      nav,
      "button",
      c.Messages[0]?.content || "Untitled",
      c.ID === chat.ID && !library ? "current" : "",
    );
    b.title = b.textContent;
    b.disabled = busy;
    b.onclick = () => openChat(c);
  }
  if (library) renderLibrary();
}
function bottom() {
  const feed = $("#feed");
  feed.scrollTop = feed.scrollHeight;
}
function openChat(c) {
  library = false;
  chat = c;
  $("#feed").replaceChildren();
  $("textarea").value = "";
  for (const m of c.Messages) add($("#feed"), "article", m.content, m.role);
  render();
  bottom();
  $("textarea").focus();
}
function persist() {
  chats = [chat, ...chats.filter((c) => c.ID !== chat.ID)];
  saveChat(chat).catch((e) => warn("Could not save chat. " + e));
}
async function start(kind, c = {}) {
  if (job) return;
  job = kind;
  warn("");
  $("#progress").textContent = kind === "pull" ? "Preparing download…" : "";
  render();
  try {
    if (!(await startJob(kind, c))) throw Error("Another job is running.");
  } catch (e) {
    window.receive({ Kind: "failed", Text: String(e) });
  }
}
window.receive = ({ Kind, Text, Models }) => {
  if (Kind === "models") {
    models = Models;
    online = true;
    return;
  }
  if (Kind === "progress") {
    $("#progress").textContent = Text;
    return;
  }
  if (Kind === "token") {
    const feed = $("#feed"),
      follow = feed.scrollHeight - feed.scrollTop - feed.clientHeight < 70;
    if (!reply) {
      feed.querySelector(".waiting")?.remove();
      reply = add(feed, "article", "", "assistant");
    }
    reply.append(document.createTextNode(Text));
    if (follow) bottom();
    return;
  }
  const ended = job;
  job = "";
  if (ended === "scan" && Kind === "failed") {
    models = [];
    online = false;
  }
  if (ended === "chat") {
    if (reply) {
      chat.Messages.push({ role: "assistant", content: reply.textContent });
      reply = null;
      persist();
    } else if (Kind === "done")
      warn("The model returned an empty reply. Try another prompt.");
    $("#feed").querySelector(".waiting")?.remove();
  }
  if (Kind === "failed") warn(Text, !online);
  if (Kind === "stopped") warn("Stopped.");
  if (ended === "pull") {
    $("#progress").textContent = "";
    if (Kind === "done") {
      chosen[pending.split(":")[0]] = pending;
      $("#search").value = pending;
      $("#models").scrollTop = 0;
      $("#size").value = "99999";
      $("#filters button").click();
      start("scan");
      return;
    }
  }
  render();
};
function send() {
  if (job === "chat") {
    cancelJob();
    return;
  }
  const input = $("textarea"),
    text = input.value.trim();
  if (!text || !online || job || !chat.Model) return;
  input.value = "";
  chat.Messages.push({ role: "user", content: text });
  persist();
  add($("#feed"), "article", text, "user");
  add($("#feed"), "p", "Generating…", "waiting");
  start("chat", chat);
  bottom();
}
$("#send").onclick = send;
$("textarea").onkeydown = (e) => {
  if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
    e.preventDefault();
    if (!job) send();
  }
};
$("#new").onclick = () => openChat(fresh());
$("#back").onclick =
  $("#library").onclick =
  $("#browse").onclick =
    () => {
      library = !library;
      render();
      if (library) {
        $("#search").focus();
        refreshHardware();
      } else $("textarea").focus();
    };
$("#refresh").onclick = () => start("scan");
$("#cancel").onclick = () => cancelJob();
$("#active").onchange = (e) => {
  chat.Model = e.target.value;
  showModel();
};
$("#delete").onclick = async () => {
  if (!confirm("Delete this conversation from Echo?")) return;
  const id = chat.ID;
  try {
    await removeChat(id);
    chats = chats.filter((c) => c.ID !== id);
    openChat(fresh());
  } catch (e) {
    warn(String(e));
  }
};
loadChats()
  .then((list) => {
    chats = list;
    openChat(chats[0] || fresh());
    start("scan");
  })
  .catch((e) => warn("History could not be opened. " + e));
