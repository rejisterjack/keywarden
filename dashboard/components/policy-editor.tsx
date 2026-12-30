"use client";

import { useActionState, useState } from "react";
import { applyPolicy } from "@/lib/actions";

const regoStarter = `package keywarden

import rego.v1

decision := {"effect": "allow", "rule_id": "orders-read"} if {
  input.agent_id == "support"
  input.tool_id == "orders"
  input.name == "query"
  input.sql_class == "read"
}`;

export function PolicyEditor({ document, rego }: { document: string; rego?: string }) {
  const [mode, setMode] = useState(rego ? "rego" : "json");
  const [drafts, setDrafts] = useState<Record<string, string>>({ json: document, rego: rego ?? regoStarter });
  const [error, submit, pending] = useActionState(
    async (_previous: string | null, form: FormData) => applyPolicy(form),
    null,
  );
  return (
    <form action={submit} className="card">
      <label htmlFor="mode">Editor</label>
      <select id="mode" name="mode" value={mode} onChange={e => setMode(e.target.value)}>
        <option value="json">Policy JSON</option>
        <option value="rego">Rego module</option>
      </select>
      <p className="meta">
        {mode === "rego"
          ? "Use package keywarden. Return a decision with effect allow, deny or require_approval. Undefined decisions deny the call."
          : "Rules run in order. The first match wins and unmatched calls are denied. Full Rego policy documents are also accepted."}
      </p>
      <label htmlFor="document">{mode === "rego" ? "Rego module" : "Policy document"}</label>
      <textarea id="document" name="document" className="mono" rows={18} required spellCheck={false}
        value={drafts[mode]} onChange={e => setDrafts({ ...drafts, [mode]: e.target.value })} />
      {error && <p className="error" role="alert">{error}</p>}
      <p className="meta">Each editor has a separate draft. Applying replaces the entire active policy with the visible draft.</p>
      <button type="submit" disabled={pending}>{pending ? "Applying…" : "Apply policy"}</button>
    </form>
  );
}
