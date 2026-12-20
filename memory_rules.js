"use strict";

// Follow-ups can refer only to the user's own words in the current thread.
function refersToMemory(text) {
  const request = text
    .trim()
    .replace(/^(?:(?:can|could|would) you |i want you to )?(?:please )?/i, "")
    .replace(/[.!?]+$/, "")
    .replace(/\s+please$/i, "")
    .replace(/\s+/g, " ");
  return /^(?:(?:add|save|store|put)(?: (?:all )?(?:of )?(?:this|that|these|those|it|them|everything|my (?:previous|last) message)(?: (?:things?|details?|facts?|information|info|messages?|preferences?))?)? (?:in|into|to) (?:(?:my|your|the|our) )?(?:memory|memories)|remember (?:all (?:of )?)?(?:this|that|these|those|it|them|my (?:previous|last) message)(?: (?:things?|details?|facts?|information|info|preferences?))?)$/i.test(
    request,
  );
}
function memoryRequest(text, auto) {
  text = text.trim();
  if (refersToMemory(text)) return "";
  const direct = text.match(
    /^(?:(?:can|could|would) you |i want you to )?(?:please\s+)?(?:\/?remember|(?:add|save|store)(?: this)? (?:to|in) (?:your |my )?(?:memory|memories)|keep in mind|don['’]t forget)\b(?:\s+that\b|\s+this\s*(?=:))?[\s,:–—-]+([\s\S]+)$/i,
  );
  if (direct) {
    const value = direct[1].trim();
    if (
      /^(?:when|what|who|how|where|why|if|that|this|me)\b.*\?$/i.test(value) ||
      /^(?:me|that|this)[.!?]*$/i.test(value)
    )
      return "";
    return value.replace(/\?$/, "").trim();
  }
  if (
    !auto ||
    /\b(?:password|secret|pin|token|key|this time|for now|today|do not|don['’]t|never (?:save|store|remember)|only (?:for|in) this chat)\b|[?]/i.test(
      text,
    )
  )
    return "";
  // A persistent address instruction may introduce a whole profile.
  if (
    /^(?:(?:every ?time|whenever) (?:you (?:chat|talk|speak) (?:to|with) me|we (?:chat|talk|speak))[, ]+|(?:from now on|in every chat)[, ]+)?(?:please )?(?:always )?call me\s+\S/i.test(
      text,
    )
  )
    return text;
  if (/^I prefer [^.!?\n]{1,140}[.!]?$/i.test(text)) return text;
  return "";
}
function previousMemory(messages) {
  for (let i = messages.length - 1; i >= 0; i--) {
    const m = messages[i];
    if (m.role === "user" && !refersToMemory(m.content)) {
      return memoryRequest(m.content, false) || m.content.trim();
    }
  }
  return "";
}
if (typeof module !== "undefined")
  module.exports = { memoryRequest, refersToMemory, previousMemory };
