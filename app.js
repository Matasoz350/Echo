"use strict";
const $ = (q) => document.querySelector(q);
const catalog = [
  ["qwen3:8b", "Qwen 3", "General chat and problem solving", "5.2 GB"],
  ["gemma3:4b", "Gemma 3", "Quick answers and writing", "3.4 GB"],
  ["qwen2.5-coder:7b", "Qwen 2.5 Coder", "Programming and debugging", "4.7 GB"],
];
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
for (let n = 0; n < 29; n++) {
  const a = add($(".wave"), "i");
  a.style.height =
    6 +
    Math.exp(-((n - 14) ** 2) / 65) * (21 + 40 * Math.cos(n * 0.78) ** 2) +
    "px";
  a.style.opacity = 0.32 + 0.68 * Math.exp(-((n - 14) ** 2) / 90);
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
  document.querySelector("#library").textContent = library
    ? "←　Back to chat"
    : "▦　Model library";
  $("#state").textContent =
    job === "scan"
      ? "Checking…"
      : online
        ? "●  Ollama online"
        : "○  Ollama offline";
  $("#state").className = online ? "live" : "";
  $("#heading").textContent = library ? "Model library" : "Chat";
  $("#chat").hidden = library;
  $("#models").hidden = !library;
  $("#feed").hidden = !chat.Messages.length;
  $("#welcome").hidden = !!chat.Messages.length;
  $("#welcome p").textContent = !online
    ? "Start Ollama, then refresh your models."
    : models.length
      ? "Chat locally with " + chat.Model
      : "Download a model to start chatting.";
  $("#browse").hidden = !!models.length;
  $("#compose").hidden = !models.length || !online;
  $("#delete").hidden = library || !chat.Messages.length;
  for (const id of ["delete", "refresh", "library", "new", "browse"])
    $("#" + id).disabled = busy;
  const sel = $("select");
  sel.hidden = library || !models.length;
  sel.disabled = busy;
  sel.replaceChildren();
  for (const name of models) add(sel, "option", name).value = name;
  if (models.length && !models.includes(chat.Model)) chat.Model = models[0];
  sel.value = chat.Model;
  $("#send").textContent = job === "chat" ? "■" : "↑";
  $("#send").ariaLabel = job === "chat" ? "Stop response" : "Send message";
  $("#send").disabled = busy && job !== "chat";
  $("#cancel").hidden = job !== "pull";
  const nav = $("nav");
  nav.replaceChildren();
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
  const cards = $("#cards");
  cards.replaceChildren();
  for (const [id, title, desc, size] of catalog) {
    const card = add(cards, "div", "", "card"),
      info = add(card, "div");
    add(info, "b", title);
    add(info, "p", id + " · " + desc);
    const exists = models.includes(id);
    add(card, "span", exists ? "Installed" : size);
    const b = add(
      card,
      "button",
      exists ? "Chat" : "Download",
      exists ? "accent" : "",
    );
    b.disabled = busy || !online;
    b.onclick = () =>
      exists
        ? openChat({ ...fresh(), Model: id })
        : start("pull", { Model: id });
  }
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
$("#library").onclick = $("#browse").onclick = () => {
  library = !library;
  render();
  $("#library").textContent = library ? "←　Back to chat" : "▦　Model library";
};
$("#refresh").onclick = () => start("scan");
$("#cancel").onclick = () => cancelJob();
$("select").onchange = (e) => (chat.Model = e.target.value);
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
