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
    fields = [
      "microphone",
      "gain",
      "engine",
      "speaker",
      "language",
      "tone",
      "rate",
      "speakMode",
      "city",
    ];
  let serial = 0,
    session = null,
    transcript = null,
    mini = false,
    changing = false,
    inVoice = false,
    muted = false,
    silence = 0;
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
  const engine = $("#engine"),
    testWords = $("#testWords");
  const showEngine = () => {
    $("#speechLanguage").hidden = engine.value !== "windows";
    $("#engineNote").textContent = engine.options[0].disabled
      ? "Whisper files missing. Extract the whole ZIP, including Voice. Windows speech is available as a fallback."
      : "Test speech shows the words here without sending a message.";
  };
  engine.onchange = showEngine;
  const voiceNames = [
    "Default · US",
    "Bella · US",
    "Nicole · US",
    "Sarah · US",
    "Sky · US",
    "Adam · US",
    "Michael · US",
    "Emma · UK",
    "Isabella · UK",
    "George · UK",
    "Lewis · UK",
  ];
  const speakers = hasSpeakers()
    .then((available) => {
      if (!available) return false;
      const group = add($("#speaker"), "optgroup");
      group.label = "Kokoro · English";
      voiceNames.forEach((v, i) => {
        add(group, "option", v).value = "kokoro:" + i;
      });
      return true;
    })
    .catch(() => false);
  const loaded = Promise.all([readCore(), speakers])
    .then(([raw, available]) => {
      const data = JSON.parse(raw || "{}");
      if (available && !Object.hasOwn(data, "speaker"))
        data.speaker = "kokoro:1";
      if (!available && data.speaker?.startsWith("kokoro:")) data.speaker = "";
      if (!data.engine && data.language && !/^en-/i.test(data.language))
        engine.value = "windows";
      for (const k of fields) {
        if (typeof data[k] !== "string") continue;
        if (k === "speaker" || k === "language") option($("#" + k), data[k]);
        if (k === "microphone" && data[k])
          add($("#microphone"), "option", "Saved input").value = data[k];
        $("#" + k).value = data[k];
      }
    })
    .catch(() => warn("Could not read Echo Core preferences."))
    .then(() => hasWhisper())
    .then((available) => {
      if (!available) {
        engine.value = "windows";
        engine.options[0].disabled = true;
      }
      showEngine();
    });
  const picker = $("#microphone"),
    gain = $("#gain"),
    meter = $("#inputMeter"),
    note = $("#inputNote"),
    test = $("#testInput");
  let peak = 0;
  function showGain() {
    $("#gainLabel").value = gain.value + "%";
  }
  async function refreshInputs() {
    if (session?.mode === "meter") pause();
    const previous = picker.value;
    showGain();
    try {
      const devices = await listMicrophones();
      const current = devices.find((d) => d.Default);
      picker.replaceChildren();
      add(
        picker,
        "option",
        "Windows default" + (current ? " · " + current.Name : ""),
      ).value = "";
      for (const d of devices) add(picker, "option", d.Name).value = d.ID;
      if (previous && !devices.some((d) => d.ID === previous))
        add(picker, "option", "Disconnected · choose another input").value =
          previous;
      picker.value = previous;
      note.textContent = !devices.length
        ? "No input found. Connect a microphone, then refresh."
        : previous && !devices.some((d) => d.ID === previous)
          ? "Reconnect your saved microphone or choose a new one."
          : "Speak normally during the 20-second test. Adjust the boost if needed.";
    } catch (e) {
      note.textContent = String(e);
    }
  }
  $("#refreshInputs").onclick = refreshInputs;
  picker.onchange = () => {
    const testing = session?.mode === "meter";
    if (testing) pause();
    note.textContent = "Tap Test mic and speak normally.";
    if (testing) startMeter();
  };
  gain.oninput = showGain;
  gain.onchange = () => {
    if (session?.mode === "meter") {
      pause();
      startMeter();
    }
  };
  function startMeter() {
    peak = 0;
    note.textContent = "Starting microphone…";
    run("meter");
  }
  function stopMeter() {
    pause();
    note.textContent = levelAdvice(peak);
  }
  function levelAdvice(n) {
    if (n === 0)
      return "No signal. Check the mic, mute switch and Windows permissions.";
    if (n < 7) return "Very quiet. Raise the boost or try another microphone.";
    if (n >= 96) return "Too loud. Reduce the boost to avoid distortion.";
    return "Good signal. Use your normal speaking voice.";
  }
  test.onclick = () => (session?.mode === "meter" ? stopMeter() : startMeter());
  testWords.onclick = () => {
    if (session?.mode === "preview") {
      pause();
      note.textContent = "Speech test stopped.";
      return;
    }
    note.textContent = "Starting microphone…";
    run("preview");
  };
  function phase() {
    if (!inVoice) return;
    const active = session?.mode;
    const speaking = active === "stream" || active === "speak";
    const text = speaking
      ? session.playing
        ? "Speaking"
        : "Preparing voice"
      : reply
        ? "Thinking"
        : muted
          ? "Microphone muted"
          : session?.decoder
            ? "Transcribing"
            : session?.listening
              ? "Listening"
              : active
                ? "Starting mic"
                : "Ready";
    $("#voicePhase").textContent = text;
    $("#voicePause").setAttribute("aria-pressed", String(muted));
    $("#voicePause").title = muted ? "Resume listening" : "Mute microphone";
    $("#voicePause").setAttribute("aria-label", $("#voicePause").title);
    $("#voiceSkip").disabled = !speaking && !reply;
    $("#voiceWeb").setAttribute("aria-checked", String(enabled(webSwitch)));
    $("#voiceAgent").setAttribute("aria-checked", String(enabled(agentSwitch)));
    $("#voiceHelp").textContent = pendingAgent
      ? "Say yes or no · Stays on for this session · Esc to cancel"
      : muted
        ? "Tap the microphone to resume"
        : enabled(agentSwitch) || enabled(webSwitch)
          ? "Voice requests use the enabled tools automatically."
          : "Speak naturally, then pause. Echo listens again after replying.";
    document.body.dataset.phase = text;
  }
  function line(text) {
    if (!inVoice) return;
    $("#voiceLine").textContent =
      text.length > 146 ? "…" + text.slice(-143) : text;
  }
  function leaveVoice() {
    warmVoice("", "").catch(() => {});
    inVoice = false;
    if (liveScreen) setDisplay(false);
    if (reply) reply.muted = true;
    pause();
    muted = false;
    document.body.classList.remove("inVoice");
    $("#conversation").hidden = true;
    $("#voiceLine").textContent = "";
    sync();
    bottom();
    input.focus();
  }
  function mute() {
    muted = !muted;
    if (muted && (pendingAgent || session?.mode === "listen")) pause();
    if (!muted) {
      warn("");
      silence = 0;
      resume();
    }
    phase();
  }
  function interrupt() {
    if (reply) stopReply();
    pause();
    if (!reply) resume();
    phase();
  }
  $("#voiceEnd").onclick = $("#toChat").onclick = leaveVoice;
  $("#voicePrefs").onclick = () => $("#openCore").click();
  $("#voicePause").onclick = mute;
  $("#voiceSkip").onclick = interrupt;
  $("#voiceWeb").onclick = () => {
    if (pendingAgent || session?.mode === "listen") pause();
    webSwitch.click();
    resume();
    phase();
  };
  $("#voiceAgent").onclick = async () => {
    if (pendingAgent) return pendingAgent(true);
    if (session?.mode === "listen") pause();
    await agentSwitch.onclick();
    resume();
    phase();
  };
  function display(label = "") {
    phase();
    const preview = session?.mode === "preview";
    testWords.textContent = preview ? "Stop test" : "Test speech";
    testWords.setAttribute("aria-pressed", String(preview));
    for (const element of [
      picker,
      gain,
      engine,
      $("#language"),
      test,
      $("#sample"),
      $("#refreshInputs"),
    ])
      element.disabled = preview;
    state.style.removeProperty("--signal");
    const testing = session?.mode === "meter";
    test.textContent = testing ? "Stop test" : "Test mic";
    test.setAttribute("aria-pressed", String(testing));
    if (!testing && !preview) meter.value = 0;
    state.title = session?.device
      ? "Stop voice · " + session.device
      : "Stop voice";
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
  // Only a reply to this question, in the original conversation, can enable tools.
  let pendingAgent = null;
  function askAgent(spoken) {
    const row = $("#agentQuestion"),
      owner = chat,
      model = chat.Model;
    const question = "Should I turn on Agent Mode and continue?";
    return new Promise((resolve) => {
      let retries = 0;
      const finish = (allow) => {
        if (pendingAgent !== finish) return;
        pendingAgent = null;
        clearTimeout(timer);
        row.hidden = true;
        if (session?.permission) pause();
        const valid =
          allow && owner === chat && model === chat.Model && online && !library;
        line(valid ? "Turning on Agent Mode…" : "Agent Mode stays off.");
        resolve(valid);
      };
      const timer = setTimeout(() => finish(false), 45000);
      pendingAgent = finish;
      $("#agentYes").onclick = () => finish(true);
      $("#agentNo").onclick = () => finish(false);
      if (!inVoice) row.hidden = false;
      if (!spoken) return;
      const listen = () => {
        if (pendingAgent !== finish) return;
        run("listen");
        session.permission = true;
        session.after = (done) => {
          if (pendingAgent !== finish) return;
          const answer = ((!done?.uncertain && done?.words) || "")
            .toLowerCase()
            .replace(/[.,!?]/g, "")
            .trim();
          if (
            /^(yes|yeah|yep|sure|okay|ok|go ahead|do it|turn it on|enable agent mode)(?: please| go ahead| do it| turn it on)?$/.test(
              answer,
            )
          )
            return finish(true);
          if (
            !done ||
            /^(no|nope|no thanks|cancel|stop|never mind|don't|do not)$/.test(
              answer,
            ) ||
            retries++
          )
            return finish(false);
          askAgain("I didn't catch that. Say yes or no.");
        };
      };
      const askAgain = (text) => {
        line(text);
        if ($("#speakMode").value === "off") {
          listen();
          return;
        }
        run("speak", text);
        session.permission = true;
        session.after = listen;
      };
      askAgain(question);
    });
  }
  function ask(question, callback) {
    const listen = () => {
      run("listen");
      session.after = (done) => callback(done?.uncertain ? "" : done?.words);
    };
    if ($("#speakMode").value === "off") {
      listen();
      return;
    }
    run("speak", question);
    session.after = () => {
      if ($("#toolConsent").open) listen();
    };
  }
  function announce(text) {
    return new Promise((resolve) => {
      run("speak", text);
      session.after = resolve;
      session.ack = true;
    });
  }
  function pause() {
    if (pendingAgent) {
      pendingAgent(false);
      return;
    }
    clearTimeout(resumeTimer);
    if (!session) return;
    if (session.ack) session.after();
    if (session.mode === "stream" && reply) reply.muted = true;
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
    const enabled = () => (inVoice ? !muted : wake.checked);
    if (!enabled() || session || !idle()) return;
    resumeTimer = setTimeout(() => {
      if (enabled() && !session && idle()) run(inVoice ? "listen" : "wake");
    }, 550);
  }
  function run(mode, text = "") {
    clearTimeout(resumeTimer);
    const p = options();
    const id = String(++serial);
    session = {
      mode,
      id,
      owner: chat.ID,
      model: chat.Model,
      agent: enabled(agentSwitch),
      web: enabled(webSwitch),
    };
    display(
      mode === "voices"
        ? ""
        : ["speak", "stream"].includes(mode)
          ? "Speaking"
          : "Starting mic",
    );
    voiceCommand({
      Mode: mode === "preview" ? "listen" : mode,
      WindowsOnly: p.engine === "windows",
      ID: id,
      Voice: p.speaker,
      Microphone: p.microphone,
      Gain: Number(p.gain),
      Language: p.engine === "windows" ? p.language : "",
      Rate: Number(p.rate),
      Text: text,
    }).catch((err) =>
      receive({ ChatID: id, Kind: "error", Text: String(err) }),
    );
  }
  function receive({ ChatID, Kind, Text }) {
    if (!session || session.id !== ChatID) return;
    if (session.after && (Kind === "end" || Kind === "error")) {
      const done = session;
      session = null;
      display();
      done.after(Kind === "error" ? null : done);
      return;
    }
    switch (Kind) {
      case "input":
        session.device = Text;
        if (!picker.value)
          picker.options[0].textContent = "Windows default · " + Text;
        state.title = "Stop voice · " + Text;
        return;
      case "amplitude":
        session.energy = Number(Text) / 100;
        return;
      case "voiceFallback":
        warn(Text);
        return;
      case "level":
        session.energy = Number(Text) / 55;
        session.peak = Math.max(session.peak || 0, Number(Text));
        if (session.mode === "preview") meter.value = Number(Text);
        if (session.listening)
          state.style.setProperty(
            "--signal",
            Math.min(100, Number(Text) * 2) + "%",
          );
        if (session.mode === "meter") {
          peak = Math.max(peak, Number(Text));
          meter.value = Number(Text);
          note.textContent =
            peak === 0 ? "Listening for your voice…" : levelAdvice(peak);
        }
        return;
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
        if (session.after && $("#toolConsent").open)
          $("#consentVoice").textContent = "Listening · Say yes or no";
        session.listening = true;
        session.energy = 0;
        session.peak = 0;
        if (session.mode === "preview")
          note.textContent = "Listening… Say a short phrase, then pause.";
        display("Listening");
        return;
      case "fallback":
        session.fallback = Text;
        return;
      case "decoding":
        session.listening = false;
        session.decoder = Text;
        if (session.mode === "preview")
          note.textContent = "Transcribing with " + Text + "…";
        display("Transcribing");
        return;
      case "speaking":
        session.playing = true;
        display("Speaking");
        return;
      case "error":
        if (session.mode === "meter" || session.mode === "preview") {
          pause();
          note.textContent = Text;
          return;
        }
        if (inVoice && session.mode === "stream" && !panel.open) {
          pause();
          line(Text);
          resume();
          return;
        }
        if (inVoice && session.mode === "listen" && !panel.open) {
          pause();
          silence++;
          const quiet = /No microphone signal|Too little speech/.test(Text);
          if (!quiet || silence >= 2) muted = true;
          line(quiet && silence < 2 ? "Listening again…" : Text);
          phase();
          resume();
          return;
        }
        stop();
        if (panel.open) $("#voiceNote").textContent = Text;
        else warn("Voice · " + Text);
        return;
      case "uncertain":
      case "heard":
        session.uncertain = Kind === "uncertain";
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
    if (done.mode === "meter") {
      note.textContent = levelAdvice(peak);
      return;
    }
    const missed = () =>
      (done.fallback ? done.fallback + " " : "") +
      (done.peak >= 97
        ? "Audio may be distorted. Lower Input boost in Echo Core."
        : "Audio detected, but no clear words. Try Test speech in Echo Core and check the recognition language.");
    if (done.mode === "preview") {
      note.textContent = done.words
        ? (done.decoder || "Speech") +
          " heard “" +
          done.words +
          "”" +
          (done.uncertain ? " · Review suggested" : "")
        : missed();
      return;
    }
    if (done.mode === "voices") {
      $("#voiceNote").textContent =
        $("#language").options.length === 1
          ? "Hey Echo needs a Windows speech pack. You can still use the mic with Whisper."
          : "";
      resume();
      return;
    }
    if (done.mode === "wake" && !done.words && !done.missed) {
      stop();
      warn("Wake listening stopped. Check Windows speech settings.");
      return;
    }
    if ((done.mode === "listen" || done.missed) && !done.words) {
      if (inVoice) {
        line(missed());
        if (++silence >= 2) muted = true;
        phase();
      } else warn(missed());
    }
    if (
      done.words &&
      done.owner === chat.ID &&
      done.model === chat.Model &&
      idle()
    ) {
      silence = 0;
      if (
        (!done.agent && enabled(agentSwitch)) ||
        (!done.web && enabled(webSwitch))
      ) {
        if (inVoice) line("Tools changed. Please repeat your request.");
        else warn("Tools changed. Please repeat your request.");
        resume();
        return;
      }
      if (inVoice && done.uncertain) {
        line("I heard “" + done.words + "”. Please repeat that.");
        resume();
        return;
      }
      input.value = done.words;
      transcript = { owner: chat.ID, text: done.words };
      if (done.uncertain || sharedWindow || attachments.has(chat.ID)) {
        if (inVoice) leaveVoice();
        warn(
          done.uncertain
            ? "I may have misheard you. Edit the text or press Send."
            : "A file or window is attached. Check the message before sharing it.",
        );
        input.focus();
      } else {
        line(done.words);
        send("voice");
      }
    }
    resume();
  }
  function talk() {
    if (inVoice) {
      if (reply || session?.mode === "stream") interrupt();
      else mute();
      return;
    }
    pause();
    if (!ready()) {
      warn("Choose a local model and finish the current reply first.");
      return;
    }
    if (input.value) {
      warn("Send or clear your draft before speaking.");
      input.focus();
      return;
    }
    if (sharedWindow || attachments.has(chat.ID)) {
      warn(
        "Voice dictation will stay in chat while a file or screen is attached.",
      );
      run("listen");
      return;
    }
    warn("");
    warmVoice(
      chat.Model,
      items.find((m) => m.Name === chat.Model)?.Store || "ollama",
    ).catch(() => {});
    inVoice = true;
    muted = false;
    silence = 0;
    document.body.classList.add("inVoice");
    $("#conversation").hidden = false;
    $("#voiceModel").textContent = friendlyModel(chat.Model);
    line("What would you like to do?");
    sync();
    run("listen");
  }
  function shouldRead(r) {
    const mode = $("#speakMode").value;
    return (
      !r.muted &&
      !r.stopRequested &&
      !library &&
      !$("dialog[open]") &&
      (mode === "always" || (mode === "voice" && r.spoken))
    );
  }
  function segment(mode, text = "") {
    if (session?.mode !== "stream") return;
    const id = session.id;
    voiceCommand({ Mode: mode, ID: id, Text: text }).catch((e) =>
      receive({ ChatID: id, Kind: "error", Text: String(e) }),
    );
  }
  function clean(text) {
    return text
      .replace(
        /\x60\x60\x60[\s\S]*?(?:\x60\x60\x60|$)/g,
        "Code is in the chat.",
      )
      .replace(/https?:\/\/\S+/g, "link")
      .replace(/[*#\x60]/g, "")
      .trim();
  }
  function stream(r, final = false) {
    line(r.text);
    if (!shouldRead(r) || (!final && (r.actions || r.screen || r.cloud)))
      return;
    const start = r.readAt || 0;
    if (start >= 1350) return;
    const list = /^(Windows Start apps|\d+ results in [A-Z]:)/i.test(r.text);
    const pending = r.text.slice(start, list ? 320 : 1350);
    let count = pending.length;
    if (!final) {
      if (list) return;
      const boundary = /[.!?](?=\s)|\n/.exec(pending);
      if (
        !boundary ||
        pending.slice(0, boundary.index + 1).includes("\x60".repeat(3))
      )
        return;
      count = boundary.index + 1;
    }
    const chunk = clean(pending.slice(0, count));
    r.readAt = start + count;
    if (!chunk) return;
    if (!r.streaming) {
      r.streaming = true;
      run("stream", chunk);
    } else segment("part", chunk);
  }
  function finish(r, kind, here) {
    if (kind === "failed" && here)
      line($("#notice").textContent || r.text || "Request failed. Check chat.");
    if (kind === "failed" && here && r.agent && !r.screen && !library) {
      const b = add($("#notice"), "button", "Choose a window…");
      b.onclick = () => {
        if (!reply && !sharedWindow) screenButton.click();
      };
    }
    if (
      here &&
      shouldRead(r) &&
      r.announce &&
      !r.streaming &&
      (kind === "failed" || (kind === "done" && r.actions))
    ) {
      const result =
        kind === "failed"
          ? "I couldn't finish. " + r.failure
          : r.observation
            ? r.observation
            : r.lastVerified
              ? "Confirmed. " + r.lastResult
              : "I couldn't confirm this step. " + r.lastResult;
      line(result);
      run("speak", clean(result).slice(0, 480));
      return;
    }
    if (kind === "done" && here && shouldRead(r) && r.text) {
      stream(r, true);
      if (r.streaming && session?.mode === "stream") {
        if (r.text.length > r.readAt) segment("part", "Read the rest in chat.");
        segment("finish");
        return;
      }
    } else if (session?.mode === "stream") pause();
    resume();
  }
  function sync() {
    if (pendingAgent && (library || !online)) pendingAgent(false);
    $("#pinCore").hidden = library;
    const docked = mini && !!chat.Messages.length;
    stage.hidden = !docked;
    $("#talkPage").hidden = library;
    $("#talkPage").disabled = !ready();
    const slot = inVoice ? $("#orbDock") : docked ? stage : $("#welcome");
    if (orb.parentElement !== slot) slot.prepend(orb);
    if (
      session &&
      !panel.open &&
      (session.owner !== chat.ID ||
        session.model !== chat.Model ||
        library ||
        !online)
    )
      pause();
    phase();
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
    $("#voiceNote").textContent = "";
    panel.showModal();
    panel.scrollTop = 0;
    run("voices");
    loaded.then(refreshInputs);
  };
  $("#coreDone").onclick = $("#closeCore").onclick = () => panel.close();
  panel.onclose = () => {
    pause();
    saveCore(JSON.stringify(options())).catch((e) => warn(String(e)));
    resume();
  };
  $("#sample").onclick = () => {
    if (session?.mode === "speak") return pause();
    run("speak", "Hello, I’m Echo. What would you like to do today?");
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
    if (pendingAgent || session?.mode === "listen" || session?.mode === "wake")
      pause();
    resume();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && !$("dialog[open]")) {
      if (pendingAgent) return pendingAgent(false);
      if (inVoice) {
        if (reply || session?.mode === "stream") interrupt();
        else leaveVoice();
      } else if (session) stop();
    }
  });
  document.addEventListener("close", resume, true);
  $("#active").addEventListener("change", sync);
  state.onclick = stop;
  $("#talkPage").onclick = mic.onclick = orb.onclick = talk;
  return {
    line,
    askAgent,
    cancelAgent: () => pendingAgent?.(false),
    ask,
    announce,
    energy: () => Math.min(1, session?.energy || 0),
    pause,
    receive,
    stream,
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
        ? " Answer in one or two short spoken sentences unless the user asks for detail."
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
  let energy = 0,
    spin = 0;
  function draw(now) {
    frame = 0;
    const big = document.body.classList.contains("inVoice");
    if ((!big && !visible) || document.hidden) return;
    if (!reduce.matches) frame = requestAnimationFrame(draw);
    if (now - last < (big ? 25 : 50) && !reduce.matches) return;
    const dt = Math.max(0, Math.min(60, now - last));
    last = now;
    const phase = document.body.dataset.phase;
    const speaking = big && phase === "Speaking",
      listening = big && phase === "Listening";
    const thinking =
      big && ["Thinking", "Preparing voice", "Transcribing"].includes(phase);
    const live =
      listening ||
      speaking ||
      (!big && document.body.classList.contains("voiceLive"));
    const target = live ? core.energy() : 0;
    energy += (target - energy) * (target > energy ? 0.5 : 0.2);
    spin +=
      dt *
      (thinking ? 0.0022 : speaking ? 0.0017 : listening ? 0.00095 : 0.00045);
    const t = reduce.matches ? 0 : spin;
    const size = Math.round(
      canvas.clientWidth * Math.min(devicePixelRatio, 2.5),
    );
    if (!size) return;
    if (canvas.width !== size) canvas.width = canvas.height = size;
    ctx.setTransform(size / 240, 0, 0, size / 240, size / 2, size / 2);
    ctx.clearRect(-120, -120, 240, 240);
    const pulse = reduce.matches ? 0 : energy;
    const breathe = Math.sin(t * 2.7) * (speaking ? 3 : 2);
    const r0 = (big ? 77 : 86) + breathe + pulse * 10;
    const glow = ctx.createRadialGradient(0, 0, 0, 0, 0, 117);
    const mint = live && !speaking;
    glow.addColorStop(0, mint ? "#88ffbd0b" : "#ffffff06");
    glow.addColorStop(0.61, mint ? "#79efaa2d" : "#eefafc1a");
    glow.addColorStop(1, "#ffffff00");
    ctx.fillStyle = glow;
    ctx.fillRect(-120, -120, 240, 240);
    if (big && live && !reduce.matches) {
      for (let j = 0; j < 3; j++) {
        const q = (t * 0.35 + j / 3) % 1;
        ctx.strokeStyle = mint ? "#8effc2" : "#fff";
        ctx.globalAlpha = (1 - q) * (0.08 + pulse * 0.15);
        ctx.lineWidth = 0.32;
        ctx.beginPath();
        ctx.arc(0, 0, r0 + q * 29, 0, Math.PI * 2);
        ctx.stroke();
      }
    }
    const rows = big ? 58 : 42;
    ctx.fillStyle = mint ? "#baffd7" : "#f4fcff";
    for (let i = 1; i < rows; i++) {
      const lat = (i * Math.PI) / rows,
        sl = Math.sin(lat),
        cl = Math.cos(lat),
        n = Math.ceil((big ? 156 : 106) * sl);
      for (let j = 0; j < n; j++) {
        const a = (2 * Math.PI * j) / n + t * 0.34;
        const wave =
          Math.sin(4 * a + 5 * lat + t * 2) + Math.cos(3 * a - 8 * lat + t);
        const ripple = Math.sin(17 * lat - 5 * t + 1.6 * Math.cos(3 * a + t));
        const r =
          r0 +
          sl *
            ((speaking ? 5 : 3.4) * wave +
              (pulse * 7 + (thinking ? 3 : 1.2)) * ripple);
        const x = r * sl * Math.cos(a),
          z = r * sl * Math.sin(a),
          y = r * cl;
        const d = z * 0.94 - y * 0.342,
          s = (big ? 0.54 : 0.8) + (d + 100) * (big ? 0.003 : 0.0044);
        ctx.globalAlpha = Math.max(
          0.08,
          Math.min(1, 0.52 + d * 0.005 + wave * 0.09 + pulse * 0.22),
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
  // Moving the orb between Chat and Voice can batch exit and entry together.
  new IntersectionObserver((entries) => {
    visible = entries.at(-1).isIntersecting;
    refresh();
  }).observe(canvas);
  new ResizeObserver(refresh).observe(canvas);
  document.addEventListener("visibilitychange", refresh);
  reduce.addEventListener("change", refresh);
})();
