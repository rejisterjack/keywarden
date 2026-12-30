import Link from "next/link";
import { ProxyDown } from "@/components/proxy-down";
import { TaskIssuer } from "@/components/task-issuer";
import { revokeTask } from "@/lib/actions";
import { loadList, when, type Agent, type Tool, type Task } from "@/lib/api";

export default async function TasksPage({ searchParams }: { searchParams: Promise<{ error?: string }> }) {
  const { error } = await searchParams;
  const [loaded, agents, tools] = await Promise.all([
    loadList<{ tasks: Task[] }>("/v1/tasks"),
    loadList<{ agents: Agent[] }>("/v1/agents"),
    loadList<{ tools: Tool[] }>("/v1/tools"),
  ]);
  if (!loaded.data) return <ProxyDown message={loaded.error ?? "Request failed"} />;
  const now = new Date().getTime();
  const tasks = (loaded.data.tasks ?? []).map(task => ({
    ...task,
    status: task.revoked_at ? "revoked" : Date.parse(task.expires_at) <= now ? "expired" : "active",
  }));
  return (
    <>
      <h1>Tasks</h1>
      <p className="lede">An agent presents a task token to <code>POST /mcp</code>. Revoking it stops new calls immediately.</p>
      {error && <p className="error" role="alert">{error}</p>}
      {agents.error || tools.error ? (
        <p className="error" role="alert">Could not load agents or tools. Existing tasks can still be revoked.</p>
      ) : !agents.data?.agents?.length || !tools.data?.tools?.length ? (
        <p className="empty">Register an <Link href="/agents">agent</Link> and a <Link href="/tools">tool</Link> first.</p>
      ) : (
        <TaskIssuer agents={agents.data.agents} tools={tools.data.tools}
          activeIds={tasks.filter(t => t.status === "active").map(t => t.id)} />
      )}
      {tasks.length === 0 && <p className="empty">No tasks yet.</p>}
      {tasks.map(task => (
        <article className="card" key={task.id}>
          <h2>{task.agent_id}</h2>
          <div className="meta">
            <span className={`pill ${task.status === "active" ? "ok" : task.status === "revoked" ? "bad" : ""}`}>{task.status}</span>
            <span className="mono">{task.id}</span>
            <span>expires {when(task.expires_at)}</span>
            <span>created {when(task.created_at)}</span>
            <span>{task.unrestricted ? "all tools" : `tools ${(task.tool_ids ?? []).join(", ") || "—"}`}</span>
          </div>
          {task.status === "active" && (
            <form className="row" action={revokeTask}>
              <input type="hidden" name="id" value={task.id} />
              <button className="danger" type="submit">Revoke</button>
            </form>
          )}
        </article>
      ))}
    </>
  );
}
