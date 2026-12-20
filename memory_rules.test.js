const test = require("node:test");
const assert = require("node:assert/strict");
const {
  memoryRequest,
  refersToMemory,
  previousMemory,
} = require("./memory_rules.js");
const profile =
  "Every time you chat with me call me River. My main language is Italian. I like drawing. " +
  "My other hobbies include making pottery and studying how plants grow.";
test("long introductions and explicit notes", () => {
  assert.ok(profile.length > 140);
  assert.equal(memoryRequest(profile, true), profile);
  assert.equal(memoryRequest(profile, false), "");
  for (const start of [
    "remember that ",
    "/remember ",
    "Please remember: ",
    "Can you save to memory: ",
  ])
    assert.equal(memoryRequest(start + profile, false), profile);
  assert.equal(
    memoryRequest("I prefer short answers", true),
    "I prefer short answers",
  );
});
test("follow-ups use original user text even after earlier failed commands", () => {
  for (const t of [
    "add this things to memories",
    "Add these details to my memory.",
    "save that to memory",
    "please remember this",
    "can you remember all of that?",
    "add to memories",
  ])
    assert.ok(refersToMemory(t), t);
  const chat = [
    { role: "user", content: profile },
    { role: "assistant", content: "fiction" },
    { role: "user", content: "add this things to memories" },
    { role: "assistant", content: "saved!" },
  ];
  assert.equal(previousMemory(chat), profile);
  assert.equal(previousMemory(chat.slice(1)), "");
  assert.equal(
    previousMemory([{ role: "user", content: "Remember that I like art" }]),
    "I like art",
  );
});
test("questions, temporary requests and other content stay out of automatic saves", () => {
  for (const t of [
    "Do you remember me?",
    "Remember when we played?",
    "What did you save to memory?",
    "Call me River for now.",
    "Call me River. Don't save this.",
    "Call me River. My password is example.",
    "Please explain 'call me Jo'.",
  ]) {
    assert.equal(memoryRequest(t, true), "", t);
    assert.equal(refersToMemory(t), false, t);
  }
});
