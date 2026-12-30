import { ToolFields } from "@/components/tool-fields";
import { ProxyDown } from "@/components/proxy-down";
import { createTool, deleteTool } from "@/lib/actions";
import { loadList, loadMeta, pretty, when, type Tool } from "@/lib/api";

export default async function ToolsPage({
  searchParams,
}: {
  searchParams: Promise<{ error?: string }>;
}) {
  const { error } = await searchParams;
  const [meta, loaded] = await Promise.all([loadMeta(), loadList<{ tools: Tool[] }>("/v1/tools")]);
  if (loaded.error || !loaded.data) {
    return <ProxyDown message={loaded.error ?? "request failed"} />;
  }
  const tools = loaded.data.tools ?? [];
  const catalog = tools.find(t => t.seeded && t.id === "catalog");
  return (
    <>
      <h1>Tools</h1>
      <p className="lede">Real credentials are sealed here and never shown again. Agents receive a task token, not the secret.</p>
      {error ? <p className="error" role="alert">{error}</p> : null}
      {tools.length === 0 && <p className="empty">No tools yet.</p>}
      {tools.map((tool) => (
        <article className="card" key={tool.id}>
          <h2>{tool.name}</h2>
          <div className="meta">
            <span>{tool.id}</span>
            <span>{tool.kind}</span>
            {tool.seeded ? <span className="pill ok">seeded</span> : null}
            <span>{when(tool.created_at)}</span>
          </div>
          <pre>{pretty(tool.config)}</pre>
          {meta.demo_lock || tool.seeded ? null : (
            <form action={deleteTool}>
              <input type="hidden" name="id" value={tool.id} />
              <button className="ghost" type="submit">
                Delete
              </button>
            </form>
          )}
        </article>
      ))}
      {meta.demo_lock ? (
        <p className="empty">This demo does not accept new tools.</p>
      ) : (
        <form className="card" action={createTool}>
          <h2>Register a tool</h2>
          <div className="grid">
            <div>
              <label htmlFor="tool-id">Id</label>
              <input id="tool-id" name="id" className="mono" required placeholder="orders" />
            </div>
            <div>
              <label htmlFor="tool-name">Name</label>
              <input id="tool-name" name="name" required placeholder="Orders database" />
            </div>
          </div>
          <ToolFields demo={meta.demo} fixture={(catalog?.config as { url?: string })?.url} />
          <div className="row">
            <button type="submit">Save tool</button>
          </div>
        </form>
      )}
    </>
  );
}
