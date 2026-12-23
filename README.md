# Echo

Windows x64 desktop client for local Ollama chat. This is a portable preview.

1. Install and start [Ollama for Windows](https://ollama.com/download/windows).
2. Extract the entire ZIP and open Echo.exe. The app needs the Microsoft Edge WebView2 Runtime. This preview is unsigned.
3. Choose Model library, download a model and click Chat. If you already have a compatible local chat model, select it in the chat header. Click the refresh arrow after starting Ollama.
4. Send with Enter. Shift + Enter adds a line. Click the square to stop a response.

Echo uses the Ollama server at 127.0.0.1:11434. Downloads require internet access and several GB of space. Normal chats use local models. Echo Core offers a separate cloud option for a single question. For stricter offline operation, disable Ollama cloud features in Ollama. Echo stores chats in an unencrypted SQLite database at %LOCALAPPDATA%\Echo\echo.db. Models are managed by Ollama. Share only the clean distribution ZIP, never your data directory.

This preview supports text conversations, optional web searches and limited Windows automation. Updates are manual. To upgrade manually, close Echo and extract the newer ZIP into a fresh folder. Chat history stays in the same Windows account.

## Echo 0.21.0

- If Agent Mode is off, Echo asks in the conversation. Say “yes” or “no” in Voice, or use the inline buttons in Chat. Press Esc to cancel. Anyone near the microphone can answer. Screen sharing and individual action approvals remain separate. Approval continues the original request and keeps Agent Mode on until disabled or Echo closes. Initial voice acknowledgement means Echo is starting work. Check the final result and individual action receipts.
- Echo moves the Windows pointer to supported buttons and reviewed visual targets. Move the mouse or press Esc during the glide to cancel. Keep the target app visible. Windows launches and direct media controls work without a cursor click.
- App discovery also checks Desktop shortcuts, Windows App Paths and standard installation folders. Echo can try “Open NordPass” but cannot interact inside the vault. Hide private content before sharing your display.
- Try “Open Brave and go to YouTube”, then “Play an interesting video”. Echo can launch Brave, Chrome, Edge and Firefox by name. It looks for the expected hostname in the active address bar. An open browser alone does not confirm a site or video. For an unspecified browser in a combined YouTube playback request, Echo tries Brave.
- Try “Open Apple Music” followed by “Play some music”. Echo checks the Windows media session and can suggest visible controls if there is no playable queue. Say “Play the music again” to resume or “Play a random album” or “Play a playlist” to choose a visible item. Echo checks what Windows reports and may only be able to confirm playback. The app must expose useful control labels. Sign in and make sure music is available. App, region, account, language and accessibility support affect results.
- Echo can send visible control names from the target app to your local model to choose a next step. Review the proposed control in Windows. Echo checks again after pressing it. If the controls are unavailable, Echo can offer a one-task visual check with an installed local vision model. This does not retry dispatched clicks. “Open Discord and call Alex” requires one named, visible contact, detectable conversation and call controls, and approval before dialing. Echo cannot confirm that another person answered.
- Voice starts warming the selected local model while you speak. First use may still be slower. This update uses existing providers.

## Echo Core

- Keep the **Voice** folder beside **Echo.exe** when extracting the ZIP. English dictation uses the included Whisper base.en model on your CPU. Choose **Windows speech** for another installed speech language. The optional “Hey Echo” wake phrase still needs Windows speech recognition.
- Open **Echo Core → Test speech**. Wait for Listening, say “hello” and pause. Check the displayed words and engine name. This test never submits a chat, runs an action or creates a memory. If the level stays flat, use **Test mic** to find the right input. Lower the boost if the meter keeps reaching the end.
- Echo buffers up to 22 seconds of microphone audio in memory, adjusts for quiet speech and transcribes locally. It discards the audio after the attempt. Whisper returns text and confidence scores in a temporary local file that Echo removes after reading. If Whisper cannot run or returns no words, Echo can retry the same clip using Windows speech. Clear chat transcripts can auto-send, so keep Web and Agent Mode off unless you want spoken requests to use these tools automatically. Recognition can still make mistakes.


- Pick a model in the chat header or choose **Chat** in the library. Echo remembers the last local model selected or used across new chats and restarts. Opening a previous conversation preserves its model when available. If a model is unavailable, Echo uses an installed one.
- Under **Echo Core → Microphone**, select a specific device or follow the Windows default. Click **Refresh** after connecting a new headset. An unplugged selection must be reconnected or changed. Use **Test mic** to see a live peak meter for up to 20 seconds. Speak at your normal volume and adjust **Input boost** until the signal is clear. Start at 100%. Very high gain can amplify background noise. The boost applies only to Echo. The meter test does not send audio to the model.
- Local chat can begin speaking before the full answer arrives. Echo asks for short spoken replies and requests that Ollama keep the local model loaded for 15 minutes after a voice chat. First replies can take longer while the model loads. Choose a smaller model if generation remains slow.

- Click **Voice**, the orb or the microphone for a separate conversation page. Wait for **Listening**, speak and pause. The orb reacts to input and the new voices. Echo listens again after each reply. Use the mic to mute, the square to interrupt, and **Chat** or × to return to the transcript. After two missed phrases the mic may pause. Tap it to resume.
- Clear requests send automatically, including when Web or Agent Mode is enabled. Web can send spoken questions to search providers. Agent Mode can act on speech from anyone nearby. Leave both off in shared spaces. Uncertain speech prompts a repeat on the Voice page. Files and shared windows still require review in Chat. Clear existing drafts before speaking.
- Open **Echo Core → Reply voice** or the settings icon on the Voice page. Test any of 11 offline English Kokoro voices, adjust speed or select an installed Windows voice. Echo saves your choice locally. Recognition and reply voices are separate. Check desktop microphone access in Windows privacy settings if needed.
- **Listen for “Hey Echo”** is off on launch. Enable it and click Done. While the green Hey Echo indicator is visible, the microphone listens for the wake phrase, including while another app has focus. Say “Hey Echo”, pause until **Listening**, then speak. Use the green indicator or Esc to stop voice. Echo pauses wake listening during replies and speech. Leave it off in shared spaces. Speech recognition can make mistakes. Transcripts enter the same chat and memory system as typed messages. Echo does not save raw microphone audio.
- The window icon next to Echo Core switches between your full workspace and a compact always-on-top chat. Click again to restore.
- To ask a single cloud question, type the prompt without sending, then choose **Echo Core → Ask Ollama Cloud**. Check the preview and click **Send once**. This optional feature requires an [Ollama account](https://docs.ollama.com/cloud) and a working local Ollama installation. Sign in through Ollama and run `ollama pull gpt-oss:120b-cloud` if needed. Usage limits and charges may apply. Only the displayed question is sent, without chat history, memory, attachments, screen, PC information or tools. The question and response remain in local chat history. There is no automatic cloud fallback.

## Web and Agent Mode

Both switches above the prompt start off and apply across chats until you switch them off or close Echo. The question mark shows examples and limits.

### Screen

**Main screen** is a separate, view-only mode. Choose Screen → Share main screen or ask “What is on my screen?” and approve. A visible indicator stays on. Echo keeps the latest frame of the primary display in RAM, refreshing about once a second. A local vision model receives the latest view when you ask a question. The model does not analyze continuously or see earlier frames. Minimize Echo or move it aside to reveal the content you want to ask about. Hide private windows and notifications. Stop sharing with the indicator or Esc. Changing chats or leaving Voice also stops sharing.

**One window** supports reviewed visual controls and works for a single task.

Choose an installed local vision model and open the app you want to share. Click **Screen**, pick a visible window, and send one message. With Agent Mode off, ask a question such as “What does this error mean?” With Agent Mode on, try “Find Rob Run in my library.” This can take up to five reviewed actions. Echo shows the actual proposed point on a preview. Click the preview to correct the point, then approve or stop. For a field edit, check the exact field and text. The text must appear in your request.

For a one-window task Echo checks the model’s vision capability before capturing. Only the chosen window's client area is captured. Images stay in memory and go to the local Ollama endpoint, without web search, attachments, chat history or memory. Echo saves your message and the text response in chat history. Avoid private information and check every proposed action. Screen sharing expires after that task. Press Stop or Esc to cancel.

The model looks again after input. Visual observations can be wrong. Echo stops if the image stays identical or the selected window disappears. If the target changes during review, Echo discards the approval and can inspect a fresh image once. Any new action requires a new review. Some apps block capture, ignore window clicks, or lack accessible text fields. Restore minimized windows and use the standard Agent Mode tools when appropriate.

### Web

Turn on Web to look up each message, or type `/search How hot is Venus?` for a single search. Try “Weather in Paris tomorrow” for a direct forecast. Weather lookups send the city to Open-Meteo and use the first matching location. Check the returned city and country. Echo requests results from the past day for news and headline searches. For ordinary searches, the text of the current search goes to DuckDuckGo, which receives the request from your computer. Echo excludes earlier chat history, saved notes, attachments and PC details from that request. Leave personal information out of searches. Direct memory saves and standalone desktop actions skip the lookup.

Echo sends up to five public search snippets to your local model. It shows the result links below the answer and stores the titles and links with chat history. Check the links for important answers. Snippets can be incomplete, citation numbers can be wrong and the service may block automated searches. Echo shows an error when the service provides no usable results. It never gives search results permission to run desktop actions.

### Agent Mode

Echo uses Windows Shell and a fixed PowerShell query for the signed-in user's apps. It does not evaluate arbitrary commands or request administrator privileges.

- “Open Apple Music” looks up the installed app separately from playback. Echo checks for a visible Apple Music window for up to 12 seconds before confirming. This does not verify playback or sign-in.
- “List installed apps” lists Windows Start entries. “Open <app name>” can also find packaged apps without a shortcut. Windows may require confirmation.
- Try “List Downloads”, “Find notes in Documents”, “Open folder D:\Projects”, “Read notes.txt in Documents” or “Summarize D:\Projects\notes.md”. Confirm the exact location for each access. File tools work locally even with Web enabled. Results may be spoken aloud and saved in local chat history. Summaries use the selected local model.
- Use Desktop, Documents, Downloads, Pictures, Music, Videos or an absolute local path. File search checks up to 8,000 entries and six subfolder levels, showing up to 80 results. Read and summarize accept regular UTF-8 .txt, .md, .csv, .json and .log files up to 32 KiB. Private-looking paths, system directories and links may be skipped. Avoid sharing sensitive files.

No password, shell token or administrator access is needed. When switched on, Echo can perform up to eight supported actions per request. Shutdown and additional Start menu shortcuts require confirmation.

### App controls

Try “In Steam, click Library then type Rob Run into Search” or “In Discord, search for project”. For other visible apps, use the process name without .exe and the control label. Echo previews the sequence for approval. Review each button, since pressing it can change data. Press Esc or Stop to cancel remaining actions.

For supported app launches, Echo checks for a visible matching process window. A visible window may already have been open. It does not prove that the entire task succeeded. If an action fails, use Choose a window to inspect the relevant app with a vision model. Request only the remaining steps.

Echo uses Windows UI Automation to locate named controls, refreshes the match for each step, and stops on ambiguous or inaccessible targets. The text is set through a writable value and checked by reading it back. Search fields may be replaced. Other populated fields and password controls are skipped. The field value is the only result verified by typing. Named app controls do not submit a search by pressing Enter, send arbitrary keystrokes, capture screenshots or report button invocation alone as success. Some apps only expose controls when accessibility is enabled. Window contents are not sent to Ollama by this feature.

### Planning

Echo handles direct commands first. For unfamiliar action requests, the local Ollama model can propose a sequence using the current request alone. Echo checks names against the request, validates actions, and can request one revision before running the plan. Unsupported actions can still fail, and websites and apps may require manual sign-in.

- “Open Discord, Calculator and Notepad” mixes Start menu apps with built-in tools.
- “Play Rob Run” uses [Steam's ROB RUN app ID](https://store.steampowered.com/app/4262460/ROB_RUN/) even when the library path is missing. Other installed titles are checked across library drives. Steam may ask you to sign in or install a game. A launch request alone does not establish that the game is running.
- “Open Steam, select Example account and launch My Game” checks the visible Steam picker for a unique named control. Echo checks Steam’s local ActiveUser and matches the display name in loginusers.vdf. Nothing from this check is sent to the model. If only avatars appear, choose the account yourself. Echo waits up to 90 seconds for a unique active match and checks again before requesting launch. Echo looks up the game by its installed title across Steam libraries.
- “Open Twitch and go to @example” opens a channel directly. Use an exact @handle to preserve spelling. Try “Open YouTube and search for piano lessons” or “Open example.org and find tutorials”. Browser navigation sends queries to the requested service or to DuckDuckGo for a site search. This works independently of the Web switch.
- “Open GitHub and go to repositories and then go to Sudoku Duel” goes directly to Matasoz350/Sudoku1v1. Use owner/repository for other owners. Short names default to Matasoz350.
- “Open Discord and then play music on Apple Music” requests both actions in order. With duplicate shortcuts, Echo offers the first exact match, checking your Start menu before the shared one. Check its path. Apple Music supports play, pause, next and previous through the Windows media session. Start a song once if needed. Echo cannot select a specific song.
- “Open Steam and start Counter-Strike 2” sends requests to the registered Steam client. Steam handles sign-in, installation and account permissions. Echo cannot verify that the game finished loading.
- “Open Visual Studio Code” looks for an exact matching Windows Start menu shortcut. Check the displayed path before confirming. Echo passes no custom arguments.
- “Write a Python example in Notepad and save it on my Desktop” creates a uniquely named plain text file and opens it in Notepad. Code stays as text. The Desktop may sync through OneDrive.
- “Shut down my PC” opens a Windows confirmation with Cancel selected. Save work first. Confirming requests immediate shutdown without forcibly closing applications.

- “Open Calculator, Notepad and my Downloads folder” opens named Windows apps and folders. Paint, File Explorer, Desktop folder, Documents and the Echo workspace are also available.
- “Open GitHub and Wikipedia in new tabs” sends links to the default browser. The browser controls tab and window placement. You can also type a public HTTPS address or use “Open the browser and search for the solar system”. Generic browser searches send the requested terms to DuckDuckGo even when the separate Web switch is off.
- “Move my mouse to the top right” moves the pointer on the primary screen. Move the mouse yourself to interrupt.
- “Set up a math study session” asks the local model to choose up to three approved offline apps or folders. Name the apps directly if your model cannot choose.
- “Write a packing checklist in Notepad” creates a new text file in %LOCALAPPDATA%\Echo\Workspace after a complete answer and asks Windows to open it. This explicit action skips the manual file preview. Files are never overwritten.

Stop or disable Agent Mode to cancel the remaining actions. Press Esc during a desktop sequence even if a different app has focus. This does not undo actions already completed. The log shows requests accepted by Windows. A failed step stops the sequence. Echo uses a fixed PowerShell script for named app controls, Steam picker accessibility controls and Apple Music playback. It cannot execute custom commands, send arbitrary keystrokes or generally inspect the final state of another app. For games it briefly checks whether Steam reports the title running or updating.

### Automatic memory

The per-message save button is gone. For personal statements, Echo can ask the local model which parts of your latest message are worth remembering. The model picks from text you supplied. It cannot add text from assistant messages, search results or attachments. Selection adds a short local model request, and results vary across models. A receipt appears when new facts are saved. Use View to see bubbles and Undo to remove the new entries. Disable Automatic memory in Memory & PC to keep just explicit memory requests and manual entries. Avoid sharing secrets.

## Build

Use Go 1.26 on Windows x64. Run go test ./... and go build -trimpath -ldflags="-s -w -H=windowsgui" -o Echo.exe .
GitHub Actions tests and packages each main push. Bump version in main_windows.go before pushing a matching vX.Y.Z tag to create a GitHub Release. Release visibility follows repository visibility.

## Model library in 0.2.0

Browse 46 families and 708 local variants, including alternative quantizations of the same model. Search by model or provider, filter by task and file size, then use the version menu to choose a download. The catalog is a snapshot of the [Ollama library](https://ollama.com/library). Download sizes, availability and runtime requirements can change. Some variants need more RAM or GPU memory than a typical laptop provides.

For a missing version, clear filters and search for an exact local tag in the form model:version. Custom downloads use the default Ollama library. ChatGPT and Gemini accounts are not connected. Echo supports text input only, even when a model supports other formats.

## Appearance in 0.3.0

Echo uses a black workspace, a plain text transcript and a compact model list. Monochrome icons from [Lobe Icons](https://github.com/lobehub/lobe-icons) are embedded in the executable. Model families use a family, provider or base model mark. Unrecognized custom models use the Ollama logo. An icon does not imply a cloud connection.

## Hardware and display in 0.4.0

Open **Model library → This PC** to see a local snapshot of the CPU, RAM, dedicated GPU memory, fixed volumes and display scale. Use **Rescan** to refresh it. Echo checks OLLAMA_MODELS or the default user model folder. A separately configured Ollama service may use another drive. SSD-like and HDD-like labels use the Windows seek penalty hint. Echo does not upload the hardware inventory.

Each version has a rough fit estimate for a short text conversation. Green indicates enough dedicated NVIDIA memory with headroom. Yellow indicates possible CPU use, limited headroom or uncertain GPU support. Red indicates likely insufficient disk space or memory. Gray means missing information. Echo estimates memory as 1.12 times the download size plus 1 GiB and reserves 1 GiB of VRAM and 3 GiB of system RAM. This is a heuristic, not a benchmark. It cannot measure free VRAM, driver compatibility or the actual context size. A manually entered tag may have no known size. Ratings do not prevent downloads.

Echo requests per-monitor DPI awareness before creating its window and resizes for Windows display scale changes.

## Selecting versions in 0.5.0

The default list shows standard sizes, installed versions and exact tag matches. Turn on Advanced versions to browse every variant. Names describe rough size tiers, not guaranteed performance. The star favors the largest standard download rated green among matching versions. If there is no green choice, it can suggest a small yellow option with space in available RAM and storage. It never stars a red or unrated option. Manual selections and installed versions take priority over automatic selection. Nothing downloads without confirmation.

## Storage in 0.6.0

Open **Storage** in the sidebar. Echo starts with **Ollama default** to preserve your existing setup. Select **Automatic** to preselect the fixed drive with the most free bytes or choose a specific drive. Echo saves this preference locally. Check the destination in the download dialog, where you can override it for one model. The default Ollama folder is controlled by Ollama itself and may differ from Echo's estimate if configured separately.

Drive selections use a per-user folder under Echo Models at the root of the chosen volume. Echo runs the installed Ollama CLI on a separate local port for each managed drive while Echo is open. The standalone Ollama app uses its own folder. Keep Ollama installed and avoid running two copies of Echo. If creating a folder is denied, select another writable drive. No elevation is required by Echo.

Use **Move** for a standard catalog tag. Echo copies layers locally, checks their SHA-256 digests, verifies the destination through Ollama, then asks the source server to remove the original. It won't overwrite a model. Unsupported formats or a custom folder Echo cannot locate may prevent a move. Cancelled or interrupted copies can leave verified layers on the destination. Do not edit the same model in another app during a move. **Delete** removes the selected model from that store and may affect other apps using it. Shared layers can reduce the space reclaimed. Neither action removes chat history.

## Background work in 0.7.0

Keep Echo open while using the library, storage page, history or another conversation. One reply can stream alongside one download. The background chat strip returns to the original conversation. Stop reply and Cancel download are independent. Model moves and deletions require idle tasks. The download meter follows the current layer reported by Ollama, so a new layer can start at zero. Preparation and verification have no percentage.

Echo requests direct replies on Gemma 4 and Qwen 3 and asks Ollama to retain a loaded model for five minutes. Since 0.9.1 Echo requests 4,096 tokens of context for Gemma 4 up to 6,400 bytes of message text, then uses Ollama's default. Echo asks for half the logical processors, capped at eight CPU threads. GPU processing is still handled by Ollama. Echo displays the first words immediately and batches subsequent updates roughly every 50 ms. The two-minute first-response timeout ends when visible text starts. Very large models can still take time to load or use CPU memory.

## Memory and PC access in 0.9.2

Echo splits saved paragraphs into editable facts locally. For example, “I enjoy hiking, drawing and music” makes three bubbles, each with its own text. The same rules apply to chat saves and the editor. They recognize sentence breaks, common introductions and lists. Put each fact on a new line for exact boundaries when the wording is ambiguous. Click View to highlight the results. Undo removes only new entries from that save.

On first launch Echo splits existing compound notes in the local database. The first new fact keeps the old position and manual links. If there is no room to expand a note, the original stays intact. The chat transcript is unchanged.

- Type “Remember that I prefer short answers” in chat. Echo saves the note before requesting the reply and shows an inline receipt with Undo. Automatic memory also recognizes short “I prefer” statements and full introductions beginning with “Call me” or “Every time you chat with me call me”. Switch it off in Memory & PC to save only direct requests and manual entries. Recognition uses English phrase patterns. Only user messages, including submitted voice transcripts, trigger saves.
- A follow-up such as “add these things to memories” saves the preceding user message directly, skipping model responses and repeated save commands. This local action stays out of the conversation history. Look for **Added to memory** or **Already in memory** and click **View** to verify. Echo writes and verifies the selected facts locally.
- Memory & PC opens a graph. Drag dots, pan, zoom or click Fit. Dotted lines show automatic groups based on keywords. Select a dot to edit, change group, forget or add solid links. List view lets you search and read long entries. The map starts with your existing notes. Graph layout and links are for organization only.
- Each memory can have 600 characters, with 3,600 total. All local models receive saved notes. Avoid passwords or keys. Notes are stored in the unencrypted local chat database. Forget and Undo leave chat history and in-flight requests intact.
- Share PC specs includes the latest hardware scan in chat requests until you turn it off or exit Echo. Sharing starts off. Use the model library to refresh the scan.
- Attach text sends one selected UTF-8 file (.txt, .md, .csv, .json or .log, up to 8 KiB) with the next request in that chat. Click the attachment to remove it before sending. Echo does not add the attachment or hardware snapshot directly to chat history. Replies can quote them, and history includes replies. Long inputs may exceed the model's context.
- Click Save as file under a reply, review or edit the contents, then click Create file. Echo creates a new .txt or .md file in %LOCALAPPDATA%\Echo\Workspace. Use Open workspace to find it. Echo cannot overwrite files, browse your computer independently or run model-generated commands.


## Building the offline voice pack

Run `python tools/voicepack.py` from the project directory before testing and packaging on Windows x64. The build downloads and checks the pinned [whisper.cpp Windows binaries](https://github.com/ggml-org/whisper.cpp/releases/tag/v1.9.2) and the [quantized English model](https://huggingface.co/ggerganov/whisper.cpp). It also prepares the CPU build of sherpa-onnx and the quantized Kokoro English voice pack under Voice/Speakers. See NOTICE.txt for sources and licenses. Include the resulting Voice directory and NOTICE.txt in distributions. The Windows CLI uses Microsoft Visual C++ runtime libraries. A build without the folder uses Windows speech.
