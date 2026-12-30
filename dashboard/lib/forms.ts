export function isSlug(id: string) {
  return /^[a-z][a-z0-9_-]{0,62}$/.test(id) && !id.includes("__");
}

export function isUUID(id: string) {
  return /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(id);
}

export function taskInput(form: FormData) {
  const agent_id = String(form.get("agent_id") ?? "").trim();
  const ttl_seconds = Number(form.get("ttl_seconds"));
  const tool_ids = [...new Set(form.getAll("tool_ids").map(String))];
  const all = form.get("scope") === "all";
  if (!isSlug(agent_id)) return { error: "Choose a registered agent." };
  if (!Number.isInteger(ttl_seconds) || ttl_seconds < 1 || ttl_seconds > 86400) {
    return { error: "Use a whole number of seconds between 1 and 86400." };
  }
  if (all && tool_ids.length) return { error: "Choose one scope." };
  if (!all && (!tool_ids.length || !tool_ids.every(isSlug))) {
    return { error: "Select at least one tool or explicitly allow all tools." };
  }
  return { body: { agent_id, ttl_seconds, ...(all ? {} : { tool_ids }) } };
}

export function policyInput(form: FormData) {
  const source = String(form.get("document") ?? "").trim();
  if (form.get("mode") === "rego") {
    if (!source) return { error: "Enter a Rego module." };
    return { body: JSON.stringify({ version: 1, engine: "rego", rego: source }) };
  }
  try {
    const doc = JSON.parse(source);
    if (doc && typeof doc === "object" && !Array.isArray(doc)) return { body: source };
  } catch {
    // Preserve the editor contents on validation failure.
  }
  return { error: "Enter a policy JSON object or switch to the Rego editor." };
}
