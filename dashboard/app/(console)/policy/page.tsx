import { PolicyEditor } from "@/components/policy-editor";
import { ProxyDown } from "@/components/proxy-down";
import { loadList, loadMeta, pretty, when, type Policy } from "@/lib/api";

const starter = `{
  "version": 1,
  "rules": [
    {
      "id": "orders-read",
      "match": { "agent": "support", "tool": "orders", "name": "query" },
      "when": { "sql": "read" },
      "effect": "allow"
    }
  ]
}`;

export default async function PolicyPage({
  searchParams,
}: {
  searchParams: Promise<{ error?: string }>;
}) {
  const { error } = await searchParams;
  const [meta, loaded] = await Promise.all([
    loadMeta(),
    loadList<{ policies: Policy[] }>("/v1/policies"),
  ]);
  if (loaded.error || !loaded.data) {
    return <ProxyDown message={loaded.error ?? "request failed"} />;
  }
  const policies = loaded.data.policies ?? [];
  const active = policies.find((item) => item.active) ?? null;
  return (
    <>
      <h1>Policy</h1>
      <p className="lede">Review the rules or Rego module governing the next tool call.</p>
      {error ? <p className="error" role="alert">{error}</p> : null}
      {active ? (
        <p className="meta">
          Active version {active.version}. Saving creates the next version.
        </p>
      ) : (
        <p className="empty">No policy is active, so every call is denied.</p>
      )}
      {meta.demo_lock ? (
        <pre>{pretty(active?.document ?? {})}</pre>
      ) : (
        <PolicyEditor key={active?.id ?? "new"} document={active ? pretty(active.document) : starter}
          rego={(active?.document as { rego?: string })?.rego} />
      )}

      <h2>Version history</h2>
      <p className="lede">
        Every applied document is kept. Only one version is active and evaluated.
      </p>
      {policies.length === 0 ? <p className="empty">No versions yet.</p> : null}
      {policies.map((item) => (
        <details className="card" key={item.id} open={item.active}>
          <summary>
            <span className="meta">
              <span>version {item.version}</span>
              <span>{item.active ? <span className="pill ok">active</span> : <span className="pill">retired</span>}</span>
              <span>{when(item.created_at)}</span>
            </span>
          </summary>
          <pre>{pretty(item.document)}</pre>
        </details>
      ))}
    </>
  );
}
