// One cancellable speech session at a time. A late transcript must never
// cross into another conversation or be sent with a different set of tools.
const core = (() => {
  const panel = $("#coreSettings"),
    wake = $("#wake"),
    input = $("#compose textarea"),
    orb = $("#orb"),
    state = $("#voiceState"),
    mic = $("#mic"),
    stage = $("#miniStage"),
    fields = ["speaker", "language", "tone", "rate", "speakMode", "city"];
  let serial = 0,
    session = null,
    transcript = null,
    mini = false,
    changing = false;
  const options = () =>
    Object.fromEntries(fields.map((k) => [k, $("#" + k).value]));
  const ready = () =>
    online &&
    models.includes(chat.Model) &&
    !library &&
    !reply &&
    !["move", "remove"].includes(job);
  const idle = () => ready() && !input.value && !$("dialog[open]");
  function option(el, text) {
    if (text && ![...el.options].some((o) => o.value === text))
      add(el, "option", text).value = text;
  }
  readCore()
    .then((raw) => {
      const data = JSON.parse(raw || "{}");
      for (const k of fields) {
        if (typeof data[k] !== "string") continue;
        if (k === "speaker" || k === "language") option($("#" + k), data[k]);
        $("#" + k).value = data[k];
      }
    })
    .catch(() => warn("Could not read Echo Core preferences."));
  function display(label = "") {
    state.textContent = label ? label + "  ×" : "";
    state.hidden = !label;
    const live = !!session && session.mode !== "voices";
    document.body.classList.toggle("voiceLive", live);
    for (const button of [mic, orb]) {
      button.title = live ? "Stop voice" : "Speak to Echo";
      button.setAttribute("aria-label", button.title);
      button.setAttribute("aria-pressed", String(live));
    }
    $("#sample").textContent =
      session?.mode === "speak" ? "Stop" : "Test voice";
  }
  function pause() {
    clearTimeout(resumeTimer);
    if (!session) return;
    session = null;
    voiceCommand({ Mode: "stop", ID: String(++serial) }).catch((e) =>
      warn(String(e)),
    );
    display();
  }
  function stop() {
    wake.checked = false;
    pause();
  }
  let resumeTimer;
  function resume() {
    clearTimeout(resumeTimer);
    if (!wake.checked || session || !idle()) return;
    resumeTimer = setTimeout(() => {
      if (wake.checked && !session && idle()) run("wake");
    }, 350);
  }
  function run(mode, text = "") {
    clearTimeout(resumeTimer);
    const p = options();
    const id = String(++serial);
    session = { mode, id, owner: chat.ID, model: chat.Model };
    display(
      mode === "voices" ? "" : mode === "speak" ? "Speaking" : "Starting mic",
    );
    voiceCommand({
      Mode: mode,
      ID: id,
      Voice: p.speaker,
      Language: p.language,
      Rate: Number(p.rate),
      Text: text,
    }).catch((err) =>
      receive({ ChatID: id, Kind: "error", Text: String(err) }),
    );
  }
  function receive({ ChatID, Kind, Text }) {
    if (!session || session.id !== ChatID) return;
    switch (Kind) {
      case "language":
        option($("#language"), Text);
        return;
      case "voice":
        option($("#speaker"), Text);
        return;
      case "armed":
        display("Hey Echo");
        return;
      case "listening":
        display("Listening");
        return;
      case "speaking":
        display("Speaking");
        return;
      case "error":
        stop();
        if (panel.open) $("#voiceNote").textContent = Text;
        else warn("Voice · " + Text);
        return;
      case "heard":
        session.words = Text.trim().slice(0, 16000);
        return;
      case "missed":
        session.missed = true;
        return;
      case "end":
        break;
      default:
        return;
    }
    const done = session;
    session = null;
    display();
    if (done.mode === "voices") {
      $("#voiceNote").textContent =
        $("#language").options.length === 1
          ? "No recognition language found. Install a Windows speech pack."
          : "";
      resume();
      return;
    }
    if (done.mode === "wake" && !done.words && !done.missed) {
      stop();
      warn("Wake listening stopped. Check Windows speech settings.");
      return;
    }
    if (done.mode === "listen" && !done.words)
      warn("I didn’t catch that. Tap the microphone to try again.");
    if (
      done.words &&
      done.owner === chat.ID &&
      done.model === chat.Model &&
      idle()
    ) {
      input.value = done.words;
      transcript = { owner: chat.ID, text: done.words };
      if (
        enabled(webSwitch) ||
        enabled(agentSwitch) ||
        sharedWindow ||
        attachments.has(chat.ID) ||
        /^\/search\b/i.test(done.words)
      ) {
        warn("Check the transcript, then press Send to use your tools.");
        input.focus();
      } else send("voice");
    }
    resume();
  }
  function talk() {
    if (session) return stop();
    if (!ready()) {
      warn("Choose a local model and finish the current reply first.");
      return;
    }
    if (input.value) {
      warn("Send or clear your draft before speaking.");
      input.focus();
      return;
    }
    warn("");
    run("listen");
  }
  function finish(r, kind, here) {
    if (kind === "failed" && here && r.agent && !r.screen && !library) {
      const b = add($("#notice"), "button", "Choose a window…");
      b.onclick = () => {
        if (!reply && !sharedWindow) screenButton.click();
      };
    }
    const mode = $("#speakMode").value;
    if (
      kind === "done" &&
      here &&
      !library &&
      !$("dialog[open]") &&
      r.text &&
      (mode === "always" || (mode === "voice" && r.spoken))
    ) {
      const speak = r.text
        .replace(/\x60\x60\x60[\s\S]*?\x60\x60\x60/g, "Code is in the chat.")
        .replace(/https?:\/\/\S+/g, "link")
        .replace(/[*#`]/g, "")
        .trim();
      if (speak) {
        run(
          "speak",
          speak.length > 1400
            ? speak.slice(0, 1350) + "… Read the rest in chat."
            : speak,
        );
        return;
      }
    }
    resume();
  }
  function sync() {
    $("#pinCore").hidden = library;
    const docked = mini && !!chat.Messages.length;
    stage.hidden = !docked;
    const slot = docked ? stage : $("#welcome");
    if (orb.parentElement !== slot) slot.prepend(orb);
    if (
      session &&
      (session.owner !== chat.ID ||
        session.model !== chat.Model ||
        library ||
        !online)
    )
      pause();
    mic.disabled = !!reply;
    document.body.classList.toggle("coreBusy", !!reply);
    resume();
  }
  async function toggleFloat() {
    if (changing) return;
    changing = true;
    try {
      await floatCore(!mini);
      mini = !mini;
      document.body.classList.toggle("mini", mini);
      const pin = $("#pinCore");
      pin.title = mini ? "Restore full window" : "Float above other windows";
      pin.setAttribute("aria-label", pin.title);
      pin.setAttribute("aria-pressed", String(mini));
      sync();
      bottom();
    } catch (e) {
      warn(String(e));
    } finally {
      changing = false;
    }
  }
  $("#pinCore").onclick = toggleFloat;
  $("#browse").addEventListener("click", () => {
    if (mini) toggleFloat();
  });
  $("#openCore").onclick = () => {
    pause();
    wake.disabled = !online || !models.length || library;
    $("#cloudOnce").disabled =
      !ready() ||
      !input.value.trim() ||
      !!sharedWindow ||
      attachments.has(chat.ID);
    $("#cloudOnce").title =
      "Type a question in the chat box first. Remove any screen or file.";
    $("#voiceNote").textContent = "Checking Windows voices…";
    panel.showModal();
    run("voices");
  };
  $("#coreDone").onclick = $("#closeCore").onclick = () => panel.close();
  panel.onclose = () => {
    pause();
    saveCore(JSON.stringify(options())).catch((e) => warn(String(e)));
    resume();
  };
  $("#sample").onclick = () => {
    if (session?.mode === "speak") return pause();
    run("speak", "Hello, I’m Echo. What would you like to do?");
  };
  $("#cloudOnce").onclick = () => {
    if (
      !ready() ||
      !input.value.trim() ||
      sharedWindow ||
      attachments.has(chat.ID)
    )
      return;
    $("#cloudText").textContent = input.value.trim();
    panel.close();
    $("#cloudReview").showModal();
  };
  $("#noCloud").onclick = () => $("#cloudReview").close();
  $("#yesCloud").onclick = () => {
    $("#cloudReview").close();
    if (
      ready() &&
      input.value.trim() === $("#cloudText").textContent &&
      !sharedWindow &&
      !attachments.has(chat.ID)
    )
      send("cloud");
  };
  $("#cloudReview").onclose = () => {
    $("#cloudText").textContent = "";
    resume();
  };
  input.addEventListener("input", () => {
    transcript = null;
    if (session?.mode === "listen" || session?.mode === "wake") pause();
    resume();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && session && !$("dialog[open]")) stop();
  });
  document.addEventListener("close", resume, true);
  $("#active").addEventListener("change", sync);
  state.onclick = stop;
  mic.onclick = orb.onclick = talk;
  return {
    pause,
    receive,
    finish,
    sync,
    isTranscript: (text) =>
      transcript?.owner === chat.ID && transcript.text === text,
    clearTranscript: () => {
      transcript = null;
    },
    instructions: (spoken) =>
      (({
        brief: "Keep replies brief.",
        steps: "Explain in short numbered steps.",
      })[$("#tone").value] || "") +
      (spoken
        ? " Reply conversationally in short sentences suitable for speaking."
        : ""),
  };
})();

// Project a rippling sphere of points. Only draw while the orb is visible.
(() => {
  const canvas = $("#orb canvas"),
    ctx = canvas.getContext("2d");
  if (!ctx) return;
  const reduce = matchMedia("(prefers-reduced-motion: reduce)");
  let frame = 0,
    last = -100,
    visible = false;
  function draw(now) {
    frame = 0;
    if (!visible || document.hidden) return;
    if (!reduce.matches) frame = requestAnimationFrame(draw);
    if (now - last < 48 && !reduce.matches) return;
    last = now;
    const live = document.body.classList.contains("voiceLive"),
      busy = document.body.classList.contains("coreBusy");
    const t = reduce.matches
      ? 0
      : now * (live ? 0.0023 : busy ? 0.0014 : 0.00048);
    const size = Math.round(canvas.clientWidth * Math.min(devicePixelRatio, 3));
    if (!size) return;
    if (canvas.width !== size) canvas.width = canvas.height = size;
    ctx.setTransform(size / 200, 0, 0, size / 200, size / 2, size / 2);
    ctx.clearRect(-100, -100, 200, 200);
    const glow = ctx.createRadialGradient(0, 0, 10, 0, 0, 98);
    glow.addColorStop(0, live ? "#6cf7ae24" : "#ffffff06");
    glow.addColorStop(0.7, live ? "#6cf7ae44" : "#ffffff14");
    glow.addColorStop(1, "#ffffff00");
    ctx.fillStyle = glow;
    ctx.fillRect(-100, -100, 200, 200);
    ctx.fillStyle = live ? "#aaffcc" : "#fafafa";
    for (let i = 1; i < 44; i++) {
      const lat = (i * Math.PI) / 44,
        sl = Math.sin(lat),
        cl = Math.cos(lat),
        n = Math.ceil(108 * sl);
      for (let j = 0; j < n; j++) {
        const a = (2 * Math.PI * j) / n + t * 0.33;
        const wave =
          Math.sin(4 * a + 5 * lat + t * 2) + Math.cos(3 * a - 8 * lat + t);
        const r = 73 + (live ? 5 : 3.3) * sl * wave;
        const x = r * sl * Math.cos(a),
          z = r * sl * Math.sin(a),
          y = r * cl;
        const d = z * 0.94 - y * 0.342,
          s = 0.72 + (d + 80) * 0.005;
        ctx.globalAlpha = Math.max(
          0.08,
          Math.min(1, 0.45 + d * 0.005 + wave * 0.09),
        );
        ctx.fillRect(
          x * 0.94 - (y * 0.94 + z * 0.342) * 0.342,
          (y * 0.94 + z * 0.342) * 0.94 + x * 0.342,
          s,
          s,
        );
      }
    }
    ctx.globalAlpha = 1;
  }
  function refresh() {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(draw);
  }
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    refresh();
  }).observe(canvas);
  new ResizeObserver(refresh).observe(canvas);
  document.addEventListener("visibilitychange", refresh);
  reduce.addEventListener("change", refresh);
})();
