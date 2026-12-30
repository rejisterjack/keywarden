import Link from "next/link";
import { ProxyDown } from "@/components/proxy-down";
import { Refresh } from "@/components/refresh";
import { loadList, pretty, when, type AuditEvent, type Verify } from "@/lib/api";

const pageSize = 30;

export default async function AuditPage({ searchParams }: { searchParams: Promise<{ before?: string; agent_id?: string }> }) {
  const { before, agent_id } = await searchParams;
  const cursor = before && /^\d{1,15}$/.test(before) ? Number(before) : 0;
  const agent = typeof agent_id === "string" ? agent_id.trim().slice(0, 63) : "";
  const filter = agent ? `&agent_id=${encodeURIComponent(agent)}` : "";
  const [verify, body] = await Promise.all([
    loadList<Verify>("/v1/audit/verify"),
    loadList<{ events: AuditEvent[] }>(`/v1/audit?before=${cursor}&limit=${pageSize + 1}${filter}`),
  ]);
  if (!body.data) return <ProxyDown message={body.error || "Request failed"} />;
  const events = body.data.events ?? [];
  const chain = verify.data;
  return (
    <>
      <h1>Audit</h1>
      <p className="lede">Verify the full chain for this organization. Expand an event to review its redacted record.</p>
      <p role="status" className={chain?.ok ? "success" : "error"}>
        {!chain ? `Verification unavailable. ${verify.error}` : chain.ok
          ? `Chain intact · ${chain.events} events`
          : `Chain broken at ${chain.broken_seq ?? "unknown"} · ${chain.reason ?? "mismatch"}`}
      </p>
      {chain?.org_id && <p className="meta">Organization {chain.org_id}</p>}
      {chain?.head && <p className="meta">Head <code>{chain.head}</code></p>}
      <form action="/audit" className="row toolbar">
        <label htmlFor="filter-agent">Filter by agent ID</label>
        <input id="filter-agent" name="agent_id" maxLength={63} defaultValue={agent} placeholder="support" />
        <button type="submit">Filter</button>
        {agent && <Link href="/audit">Clear</Link>}
      </form>
      <div className="row toolbar">
        {cursor ? <Link href={`/audit?before=0${filter}`}>Newest events</Link> : <span>Newest first</span>}
        <Refresh />
      </div>
      {!events.length && <p className="empty">{cursor ? "No older events." : agent ? "No matching events." : "No events yet."}</p>}
      {events.slice(0, pageSize).map(event => (
        <details key={event.seq} className="card audit-row">
          <summary>
            <span>#{event.seq}</span> <strong>{event.event_type}</strong> <time dateTime={event.created_at}>{when(event.created_at)}</time>
          </summary>
          <pre>{pretty(event.payload)}</pre>
        </details>
      ))}
      {events.length > pageSize && <Link href={`/audit?before=${events[pageSize - 1].seq}${filter}`}>Older events →</Link>}
    </>
  );
}
