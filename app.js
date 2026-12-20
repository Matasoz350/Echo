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
  [/^deepseek/, "DeepSeek", "#1674fa"],
  [/^gpt/, "OpenAI", "#21232c"],
  [/^qwen|qwq/, "Alibaba", "#7443ee"],
  [/gemma/, "Google", "#168fc6"],
  [/llama/, "Meta", "#157af0"],
  [/mistral|ministral|magistral|mixtral|devstral/, "Mistral AI", "#ea6600"],
  [/^phi/, "Microsoft", "#03867d"],
  [/granite/, "IBM", "#324eb6"],
  [/^olmo/, "Ai2", "#087764"],
  [/^glm/, "Z.ai", "#293045"],
  [/^falcon/, "TII", "#3258bf"],
  [/^smollm/, "Hugging Face", "#b87a07"],
  [/hermes/, "Nous Research", "#684bc4"],
];
function title(key) {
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
function download(id, size) {
  const dialog = $("dialog");
  $("dialog h2").textContent = "Download " + id + "?";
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
    const [, provider, color] = providers.find(([re]) => re.test(key)) || [
      null,
      "Ollama",
      "#657389",
    ];
    const label = title(key);
    const entries = Object.entries(tags)
      .map(([tag, size]) => ({ id: key + (tag ? ":" + tag : ""), tag, size }))
      .filter(
        ({ id, size }) =>
          (filter !== "Installed" || models.includes(id)) &&
          (limit === 99999 || (size && GB(size) <= limit)) &&
          [id, label, provider, category].some((x) => compact(x).includes(q)),
      );
    if (!entries.length) continue;
    total += entries.length;
    families++;
    const card = add(cards, "div", "", "card"),
      top = add(card, "div", "", "row");
    const tile = add(top, "div", label[0], "tile");
    tile.style.background =
      "linear-gradient(145deg, " +
      color +
      ",color-mix(in srgb," +
      color +
      ",white 33%))";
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
    const row = add(card, "div", "", "row"),
      sel = add(row, "select"),
      btn = add(row, "button");
    sel.ariaLabel = label + " version";
    for (const { id, tag, size } of entries) {
      const opt = add(
        sel,
        "option",
        (tag || id) +
          (size ? " · " + size : "") +
          (models.includes(id) ? " ✓" : ""),
      );
      opt.value = id;
    }
    sel.value =
      entries.find((x) => x.id === chosen[key])?.id ||
      entries.find((x) => models.includes(x.id))?.id ||
      entries[0].id;
    const update = () => {
      const id = sel.value,
        ready = models.includes(id);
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
            : "Try a family name or an exact Ollama tag like qwen3:8b.",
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
$("#search").oninput = $("#size").onchange = renderLibrary;
$("#toggle").onclick = () => {
  $("aside").hidden = !$("aside").hidden;
  render();
};
darkMode().then((value) =>
  document.documentElement.classList.toggle("dark", value),
);
$("#theme").onclick = () =>
  setDarkMode(document.documentElement.classList.toggle("dark")).catch((e) =>
    warn(String(e)),
  );
for (let i = 0; i < 35; i++) {
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  let d = "";
  for (let x = 0; x <= 164; x += 2) {
    const t = x / 164,
      a = Math.sin(t * Math.PI) ** 1.4;
    const y =
      53 +
      a * (33 * Math.sin(t * 7 + i * 0.103) + 12 * Math.cos(10 * t - i * 0.05));
    d += (x ? "L" : "M") + (x + 8) + " " + y;
  }
  path.setAttribute("d", d);
  path.setAttribute("opacity", 0.47);
  $(".hero g").append(path);
}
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
  $("#welcome p").textContent = !online
    ? "Start Ollama, then refresh your models."
    : models.length
      ? "Chat locally with " + chat.Model
      : "Download a model to start chatting.";
  $("#browse").hidden = !!models.length && !$("aside").hidden;
  $("#compose").hidden = !models.length || !online;
  $("#delete").hidden = library || !chat.Messages.length;
  for (const id of ["delete", "refresh", "library", "new", "browse"])
    $("#" + id).disabled = busy;
  const sel = $("#active");
  sel.hidden = library || !models.length;
  sel.disabled = busy;
  sel.replaceChildren();
  for (const name of models) add(sel, "option", name).value = name;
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
      if (library) $("#search").focus();
      else $("textarea").focus();
    };
$("#refresh").onclick = () => start("scan");
$("#cancel").onclick = () => cancelJob();
$("#active").onchange = (e) => (chat.Model = e.target.value);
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
