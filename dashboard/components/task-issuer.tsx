"use client";

import { useEffect, useState } from "react";
import { createTask } from "@/lib/actions";
import type { Agent, Tool } from "@/lib/api";

type Receipt = { token: string; id: string };

export function TaskIssuer({ agents, tools, activeIds }: {
  agents: Agent[];
  tools: Tool[];
  activeIds: string[];
}) {
  const [all, setAll] = useState(false);
  const [receipt, setReceipt] = useState<Receipt | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  useEffect(() => {
    if (!receipt) return;
    const clear = () => setReceipt(null);
    const timer = setTimeout(clear, 120000);
    window.addEventListener("pagehide", clear);
    return () => {
      clearTimeout(timer);
      window.removeEventListener("pagehide", clear);
    };
  }, [receipt]);

  return (
    <section className="card">
      {receipt && activeIds.includes(receipt.id) ? (
        <div role="status">
          <h2>Issued token</h2>
          <p>Copy it now. Reloading, leaving this page or waiting two minutes hides the token.</p>
          <pre>{receipt.token}</pre>
          <p className="meta">Task {receipt.id}</p>
          <button type="button" onClick={() => setReceipt(null)}>Hide token</button>
        </div>
      ) : (
        <form onSubmit={async (event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          setPending(true);
          try {
            const result = await createTask(form);
            if (result.token) setReceipt({ token: result.token, id: result.id });
            setError(result.error ?? "");
          } finally {
            setPending(false);
          }
        }}>
          <h2>Issue a task token</h2>
          <div className="grid">
            <div>
              <label htmlFor="task-agent">Agent</label>
              <select id="task-agent" name="agent_id" required defaultValue="">
                <option value="" disabled>Select an agent</option>
                {agents.map(a => <option key={a.id} value={a.id}>{a.name} ({a.id})</option>)}
              </select>
            </div>
            <div>
              <label htmlFor="task-ttl">TTL seconds</label>
              <input id="task-ttl" name="ttl_seconds" type="number" required min={1} max={86400} defaultValue={900} />
            </div>
          </div>
          <fieldset>
            <legend>Tool access</legend>
            {tools.map(t => (
              <label className="choice" key={t.id}>
                <input type="checkbox" disabled={all} name="tool_ids" value={t.id} /> {t.name} ({t.id})
              </label>
            ))}
            <label className="choice">
              <input type="checkbox" name="scope" value="all" checked={all} onChange={e => setAll(e.target.checked)} />
              All current and future tools allowed by policy
            </label>
          </fieldset>
          {error && <p className="error" role="alert">{error}</p>}
          <button type="submit" disabled={pending}>{pending ? "Issuing…" : "Create task"}</button>
        </form>
      )}
    </section>
  );
}
