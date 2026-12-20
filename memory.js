// Only user requests can create a memory. Never parse model output or attachments.
const receipts = new WeakMap();
function showReceipt(m, node) {
  const r = receipts.get(m);
  if (!r) {
    if (refersToMemory(m.content)) return;
    const action = add(node, "button", "Save to memory", "saveMemory");
    action.onclick = () => {
      action.remove();
      captureMemory(
        m,
        node,
        memoryRequest(m.content, false) || m.content.trim(),
      );
    };
    return;
  }
  r.el = add(node, "section", "", "receipt");
  r.el.setAttribute("role", "status");
  paintReceipt(r);
}
function paintReceipt(r) {
  r.el.textContent = r.status;
  if (r.saved || r.status === "Already in memory") {
    add(r.el, "button", "View").onclick = async () => {
      personal("list");
      $("#findNote").value = r.note.slice(0, 40).split("\n")[0];
      filterMap();
    };
  }
  if (r.saved)
    add(r.el, "button", "Undo").onclick = async () => {
      try {
        await forgetNote(r.note);
        r.saved = false;
        r.status = "Removed from memory";
        paintReceipt(r);
      } catch (e) {
        r.status = String(e);
        paintReceipt(r);
      }
    };
}
function captureMemory(
  m,
  node,
  note = memoryRequest(m.content, autoMemory.checked),
) {
  if (!note) {
    showReceipt(m, node);
    return;
  }
  const r = { note, status: "Saving to memory…" };
  receipts.set(m, r);
  showReceipt(m, node);
  r.pending = (async () => {
    try {
      if ((await listNotes()).includes(note)) r.status = "Already in memory";
      else {
        await saveNote(note);
        r.status = "✓ Added to memory";
        r.saved = true;
      }
    } catch (e) {
      r.status = "Memory not saved · " + String(e);
    }
    paintReceipt(r);
    if ($("#personal").open) reloadMap(true).catch(noteError);
  })();
  return r.pending;
}
function memoryFollowUp(messages, text) {
  const note = previousMemory(messages);
  if (!note) {
    warn("No previous message to save in this chat.");
    return;
  }
  // A local action, never a request for the model to invent a confirmation.
  const node = add($("#feed"), "article", text, "user");
  captureMemory({ content: text }, node, note);
  bottom();
}
const colors = {
  Personal: "#ddb7a6",
  Preferences: "#cdb2d9",
  Work: "#dda0a3",
  Learning: "#e5cf86",
  Tech: "#85b6d6",
  Ideas: "#8bcbb7",
  Other: "#999ea9",
};
function groupFor(s) {
  if (/\b(prefer|like|love|hate|always|never|answers?|responses?)\b/i.test(s))
    return "Preferences";
  if (/\b(pc|gpu|cpu|laptop|computer|windows|linux|phone)\b/i.test(s))
    return "Tech";
  if (/\b(school|learn|class|study|studying|math)\b/i.test(s))
    return "Learning";
  if (/\b(project|work|business|job|app)\b/i.test(s)) return "Work";
  if (/\b(idea|plan|want|goal)\b/i.test(s)) return "Ideas";
  if (/\b(my|i|me)\b/i.test(s)) return "Personal";
  return "Other";
}
const view = $("#viewport"),
  world = $("#world"),
  editor = $("#editor");
let nodes = [],
  links = [],
  mode = "graph",
  selected = null,
  zoom = 1,
  panX = 0,
  panY = 0;
function noteError(e) {
  $("#noteStatus").textContent = String(e);
}
function tab(name) {
  mode = name;
  $("#memPanel").hidden = name === "pc";
  $("#pcPanel").hidden = name !== "pc";
  for (const key of ["graph", "list", "pc"])
    $("#" + key + "Tab").classList.toggle("current", key === name);
  view.hidden = $("#mapTools").hidden = name !== "graph";
  $("#memoryList").hidden = name !== "list";
  if (name === "graph") fitMap();
}
function personal(name = "graph") {
  $("#personal").showModal();
  $("#findNote").value = "";
  editor.hidden = true;
  tab(name);
  reloadMap(true).catch(noteError);
}
function transform() {
  world.style.transform =
    "translate(" + panX + "px," + panY + "px) scale(" + zoom + ")";
}
function fitMap() {
  if (!nodes.length || view.hidden) return;
  const xs = nodes.map((n) => n.x),
    ys = nodes.map((n) => n.y);
  const l = Math.min(...xs),
    t = Math.min(...ys),
    r = Math.max(...xs),
    b = Math.max(...ys);
  zoom =
    Math.min(
      1.2,
      view.clientWidth / (r - l + 220),
      view.clientHeight / (b - t + 115),
    ) || 1;
  panX = (view.clientWidth - (l + r) * zoom) / 2;
  panY = (view.clientHeight - (b + t) * zoom) / 2;
  transform();
}
function magnify(factor, x = view.clientWidth / 2, y = view.clientHeight / 2) {
  const next = Math.max(0.05, Math.min(4, zoom * factor));
  panX = x + ((panX - x) * next) / zoom;
  panY = y + ((panY - y) * next) / zoom;
  zoom = next;
  transform();
}
function drawLines() {
  const svg = $("#edges");
  svg.replaceChildren();
  for (const { a, b, manual } of links) {
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute(
      "d",
      "M" +
        a.x +
        " " +
        a.y +
        " Q" +
        ((a.x + b.x) / 2 + (b.y - a.y) * 0.12) +
        " " +
        ((a.y + b.y) / 2 - (b.x - a.x) * 0.12) +
        " " +
        b.x +
        " " +
        b.y,
    );
    path.setAttribute("stroke", manual ? "#ddd" : colors[a.group]);
    path.setAttribute("opacity", manual ? ".72" : ".38");
    if (!manual) path.setAttribute("stroke-dasharray", "4 4");
    svg.append(path);
  }
}
function position(n) {
  n.dot.style.left = n.x + "px";
  n.dot.style.top = n.y + "px";
}
function filterMap() {
  const q = $("#findNote").value.trim().toLowerCase();
  let total = 0;
  for (const n of nodes) {
    const hit = (n.Note + " " + n.group).toLowerCase().includes(q);
    n.dot.style.opacity = hit ? "1" : ".12";
    n.row.hidden = !hit;
    if (hit) total++;
  }
  $("#counts").textContent =
    (q ? total + " / " : "") +
    nodes.length +
    " memories · " +
    links.length +
    " links";
}
async function reloadMap(fit) {
  const data = await getGraph();
  nodes = data.Nodes;
  const byID = new Map(nodes.map((n) => [n.ID, n]));
  links = data.Links.map(([a, b]) => ({
    a: byID.get(a),
    b: byID.get(b),
    manual: true,
  }));
  for (const id of ["dots", "legend", "memoryList"])
    $("#" + id).replaceChildren();
  const groups = new Map();
  for (const n of nodes) {
    n.group = Object.hasOwn(colors, n.Category) ? n.Category : groupFor(n.Note);
    if (!groups.has(n.group)) groups.set(n.group, []);
    groups.get(n.group).push(n);
  }
  let index = 0;
  for (const [group, items] of groups) {
    const label = add($("#legend"), "span", group);
    label.style.setProperty("--color", colors[group]);
    const angle = (index++ * 2 * Math.PI) / groups.size;
    const radius = groups.size === 1 ? 0 : Math.max(215, groups.size * 72);
    items.forEach((n, i) => {
      const theta = i * 2.4,
        dist = 100 * Math.sqrt(i);
      n.x = n.X ?? radius * Math.cos(angle) + dist * 1.6 * Math.cos(theta);
      n.y =
        n.Y ?? radius * 0.72 * Math.sin(angle) + dist * 0.83 * Math.sin(theta);
      if (
        i &&
        !links.some(
          (l) => [l.a, l.b].includes(n) && [l.a, l.b].includes(items[0]),
        )
      )
        links.push({ a: items[0], b: n, manual: false });
    });
  }
  for (const n of nodes) {
    const dot = (n.dot = add($("#dots"), "button", "", "dot"));
    dot.title = n.Note;
    dot.style.setProperty("--color", colors[n.group]);
    dot.style.setProperty(
      "--size",
      Math.min(
        24,
        11 + links.filter((l) => l.a === n || l.b === n).length * 2,
      ) + "px",
    );
    add(dot, "span", n.Note);
    position(n);
    const row = (n.row = add($("#memoryList"), "button"));
    add(row, "span", n.group).style.color = colors[n.group];
    add(row, "span", n.Note);
    row.onclick = () => editMemory(n);
    dot.onclick = (e) => {
      if (!e.detail || !dragged) editMemory(n);
    };
  }
  drawLines();
  filterMap();
  $("#emptyMap").hidden = !!nodes.length;
  noteError(
    nodes.reduce((sum, n) => sum + Array.from(n.Note).length, 0) +
      " / 3,600 characters   ·   Drag to move   ·   Dotted lines group related memories",
  );
  if (fit) fitMap();
}
let dragged = false,
  drag = null;
view.onpointerdown = (e) => {
  if (e.button !== 0) return;
  const dot = e.target.closest(".dot");
  const n = nodes.find((item) => item.dot === dot);
  dragged = false;
  drag = {
    x: e.clientX,
    y: e.clientY,
    n,
    left: n ? n.x : panX,
    top: n ? n.y : panY,
  };
  (dot || view).setPointerCapture(e.pointerId);
};
view.onpointermove = (e) => {
  if (!drag) return;
  const dx = e.clientX - drag.x,
    dy = e.clientY - drag.y;
  if (!dragged && Math.hypot(dx, dy) < 4) return;
  dragged = true;
  const n = drag.n;
  if (n) {
    n.x = drag.left + dx / zoom;
    n.y = drag.top + dy / zoom;
    position(n);
    drawLines();
  } else {
    panX = drag.left + dx;
    panY = drag.top + dy;
    transform();
  }
};
view.onpointerup = view.onpointercancel = () => {
  const n = drag?.n;
  drag = null;
  if (n && dragged) moveNode(n.ID, n.x, n.y).catch(noteError);
};
view.onwheel = (e) => {
  e.preventDefault();
  const rect = view.getBoundingClientRect();
  magnify(
    e.deltaY < 0 ? 1.12 : 1 / 1.12,
    e.clientX - rect.left,
    e.clientY - rect.top,
  );
};
function editMemory(n) {
  selected = n;
  editor.hidden = false;
  $("#editTitle").textContent = n ? "Edit memory" : "New memory";
  $("#forget").hidden = !n;
  $("#note").value = n?.Note || "";
  $("#category").value = n?.Category || "";
  const list = $("#linkList");
  list.replaceChildren();
  for (const other of nodes) {
    if (n === other) continue;
    const label = add(list, "label");
    const check = add(label, "input");
    check.type = "checkbox";
    check.value = other.ID;
    check.checked = links.some(
      (l) => l.manual && [l.a, l.b].includes(n) && [l.a, l.b].includes(other),
    );
    add(label, "span", other.Note);
  }
  if (!list.children.length)
    add(list, "p", "Add another memory to make a link.");
  $("#note").focus();
}
async function finishEdit(remove) {
  const old = selected?.Note || "";
  try {
    if (remove) await forgetNote(old);
    else
      await saveNode(
        old,
        $("#note").value,
        $("#category").value,
        Array.from($("#linkList").querySelectorAll(":checked"), (el) =>
          Number(el.value),
        ),
      );
    if (old)
      for (const c of chats)
        for (const m of c.Messages) {
          const r = receipts.get(m);
          if (r?.saved && r.note === old) {
            r.saved = false;
            r.status = remove ? "Removed from memory" : "Memory edited";
            paintReceipt(r);
          }
        }
    editor.hidden = true;
    $("#findNote").value = "";
    await reloadMap(true);
  } catch (e) {
    noteError(e);
  }
}
add($("#category"), "option", "Automatic").value = "";
for (const group of Object.keys(colors)) add($("#category"), "option", group);
$("#remember").onclick = () => finishEdit(false);
$("#forget").onclick = () => finishEdit(true);
$("#cancelEdit").onclick = () => (editor.hidden = true);
$("#newNote").onclick = $("#firstNote").onclick = () => editMemory(null);
$("#findNote").oninput = filterMap;
$("#zoomIn").onclick = () => magnify(1.25);
$("#zoomOut").onclick = () => magnify(0.8);
$("#fitMap").onclick = fitMap;
$("#settings").onclick = () => personal();
$("#closePersonal").onclick = () => $("#personal").close();
$("#folder").onclick = () => openWorkspace().catch(noteError);
for (const name of ["pc", "list", "graph"])
  $("#" + name + "Tab").onclick = () => tab(name);
window.addEventListener("resize", () => {
  if ($("#personal").open) fitMap();
});

const autoMemory = $("#autoMemory");
readAutoMemory()
  .then((enabled) => {
    autoMemory.checked = enabled;
    autoMemory.disabled = false;
  })
  .catch((e) => warn(String(e)));
autoMemory.onchange = async () => {
  autoMemory.disabled = true;
  try {
    await setAutoMemory(autoMemory.checked);
  } catch (e) {
    autoMemory.checked = !autoMemory.checked;
    noteError(e);
  } finally {
    autoMemory.disabled = false;
  }
};
