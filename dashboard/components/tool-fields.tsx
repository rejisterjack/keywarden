"use client";

import { useState } from "react";

const httpConfig = { base_url: "https://api.example.com", allowed_methods: ["GET"], path_prefix: "/v1/" };
const headers = { headers: { Authorization: "Bearer …" } };
const bearer = { access_token: "…" };
const kinds = [
  { id: "mcp_http", title: "MCP over HTTP", config: { url: "https://api.example.com/mcp" }, secret: headers },
  { id: "postgres", title: "Postgres query", config: { max_rows: 100 }, secret: { dsn: "postgres://…" } },
  { id: "mcp_stdio", title: "MCP over stdio", config: { command: "/path/to/server", args: [] }, secret: { env: {} } },
  { id: "http", title: "HTTP API", config: httpConfig, secret: headers },
  { id: "aws_http", title: "AWS SigV4 HTTP", config: httpConfig, secret: { access_key_id: "…", secret_access_key: "…" } },
  { id: "gcp_http", title: "GCP Bearer HTTP", config: httpConfig, secret: bearer },
  { id: "azure_http", title: "Azure Bearer HTTP", config: httpConfig, secret: bearer },
];

export function ToolFields({ demo, fixture }: { demo: boolean; fixture?: string }) {
  const [kind, setKind] = useState(kinds[0]);
  const config = demo && fixture && kind.id === "mcp_http" ? { url: fixture } : kind.config;
  const secret = demo ? { kw_demo: "fake", ...(kind.id === "postgres" ? { dsn: "…" } : {}) } : kind.secret;
  return (
    <>
      <label htmlFor="kind">Kind</label>
      <select id="kind" name="kind" value={kind.id}
        onChange={e => setKind(kinds.find(k => k.id === e.target.value) ?? kinds[0])}>
        {kinds.filter(k => !demo || ["mcp_http", "postgres"].includes(k.id)).map(k => (
          <option key={k.id} value={k.id}>{k.title}</option>
        ))}
      </select>
      <div key={kind.id}>
        {demo && <p className="meta">Only the fictional catalog fixture or orders database can be registered here.</p>}
        {kind.id === "mcp_stdio" && <p className="banner">Only run trusted commands. They execute on the proxy host.</p>}
        <label htmlFor="config">Public config JSON · never include credentials</label>
        <textarea id="config" name="config" className="mono" required spellCheck={false} defaultValue={JSON.stringify(config)} />
        <label htmlFor="secret">Secret JSON · write only</label>
        <textarea id="secret" name="secret" className="mono" required spellCheck={false} autoComplete="off"
          placeholder={JSON.stringify(secret)} />
      </div>
    </>
  );
}
