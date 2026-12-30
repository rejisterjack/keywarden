import Link from "next/link";
import { ProxyDown } from "@/components/proxy-down";
import { Refresh } from "@/components/refresh";
import { decide } from "@/lib/actions";
import { loadList, pretty, when, type Approval } from "@/lib/api";

export default async function ApprovalsPage({
  searchParams,
}: {
  searchParams: Promise<{ error?: string; status?: string }>;
}) {
  const { error, status } = await searchParams;
  const history = status === "all";
  const loaded = await loadList<{ approvals: Approval[] }>(`/v1/approvals?status=${history ? "all" : "pending"}`);
  if (!loaded.data) return <ProxyDown message={loaded.error ?? "Request failed"} />;
  const rows = loaded.data.approvals ?? [];
  return (
    <>
      <h1>Approvals</h1>
      <p className="lede">A decision applies only to this call and argument hash. Review the redacted arguments before deciding.</p>
      <div className="row toolbar">
        <Link href="/approvals" aria-current={!history ? "page" : undefined}>Pending</Link>
        <Link href="/approvals?status=all" aria-current={history ? "page" : undefined}>Recent activity</Link>
        <Refresh auto={!history} />
      </div>
      {error && <p role="alert" className="error">{error}</p>}
      {rows.length === 0 && <p className="empty" role="status">{history ? "No approvals recorded." : "No calls are waiting."}</p>}
      {rows.map(item => (
        <article className="card" key={item.id}>
          <h2>{item.tool_name}</h2>
          <div className="meta">
            <span className={`pill ${item.status === "approved" ? "ok" : item.status === "pending" ? "pending" : "bad"}`}>{item.status}</span>
            <span>agent {item.agent_id}</span>
            <span>tool {item.tool_id}</span>
            <span>rule {item.rule_id || "—"}</span>
            <span>{item.decided_at ? `decided ${when(item.decided_at)}` : `expires ${when(item.expires_at)}`}</span>
          </div>
          <p className="meta">{item.reason}</p>
          <pre>{pretty(item.args_redacted)}</pre>
          <p className="meta">Hash <code>{item.args_hash}</code></p>
          <p className="meta">Request {item.request_id}</p>
          {item.status === "pending" ? (
            <form action={decide}>
              <input type="hidden" name="id" value={item.id} />
              <label htmlFor={`comment-${item.id}`}>Comment</label>
              <input id={`comment-${item.id}`} name="comment" placeholder="Why this decision" />
              <div className="row">
                <button name="decision" value="approve" type="submit">Approve</button>
                <button className="danger" name="decision" value="deny" type="submit">Deny</button>
              </div>
            </form>
          ) : <p>{item.decided_by} {item.comment}</p>}
        </article>
      ))}
    </>
  );
}
