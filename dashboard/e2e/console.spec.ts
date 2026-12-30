import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const password = process.env.KEYWARDEN_DASHBOARD_PASSWORD ?? "local-demo-password";
const dashboard = process.env.PLAYWRIGHT_BASE_URL ?? "http://127.0.0.1:3000";
const down = process.env.PLAYWRIGHT_DOWN_URL ?? "http://127.0.0.1:3002";
const proxy = process.env.KEYWARDEN_URL ?? "http://127.0.0.1:8080";
const admin = { Authorization: "Bearer " + (process.env.KEYWARDEN_ADMIN_TOKEN ?? "local-dev-admin-token") };

test.beforeEach(async ({ request }) => {
  for (const url of [dashboard, proxy, down]) {
    expect(["localhost", "127.0.0.1", "[::1]"]).toContain(new URL(url).hostname);
  }
  const meta = await request.get(proxy + "/v1/meta", { maxRedirects: 0 });
  expect(await meta.json()).toMatchObject({ demo: true, demo_lock: false });
});

async function signIn(page: Page, origin = dashboard) {
  await page.goto(origin + "/login");
  await page.locator("#password").fill(password);
  await page.getByRole("button", { name: /Sign In to Operator Console/ }).click();
  await expect(page).toHaveURL(/\/approvals$/);
}

test("landing simulator, section links, login and missing routes", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Update", exact: true }).click();
  await page.getByRole("button", { name: /Authorize Call/ }).click();
  await expect(page.getByText("OPERATOR APPROVED")).toBeVisible();
  await page.getByRole("button", { name: "Rego Module" }).click();
  await expect(page.locator(".kw-policy-pre")).toContainText("package keywarden");
  const missing = await page.locator("a[href^='#']").evaluateAll(links =>
    links.map(link => link.getAttribute("href")).filter(href => href && !document.querySelector(href)));
  expect(missing).toEqual([]);
  await page.getByRole("link", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.goto("/not-a-route");
  await expect(page.getByRole("heading", { name: "Page not found" })).toBeVisible();
});

test("authentication, cookie flags, logout and direct navigation", async ({ page }) => {
  await page.goto("/tasks");
  await expect(page).toHaveURL(/\/login$/);
  await page.locator("#password").fill("not-the-password");
  await page.getByRole("button", { name: /Sign In to Operator Console/ }).click();
  await expect(page.locator("main").getByRole("alert")).toHaveText("Wrong password");
  await signIn(page);
  const session = (await page.context().cookies()).find(cookie => cookie.name === "kw_session");
  expect(session).toMatchObject({ httpOnly: true, sameSite: "Lax", secure: dashboard.startsWith("https:") });
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.goto("/audit");
  await expect(page).toHaveURL(/\/login$/);
});

test("scoped task, real MCP allow, approve and deny, revocation and audit", async ({ page, request }) => {
  test.setTimeout(60000);
  await signIn(page);
  await page.goto("/tasks");
  await page.locator("#task-agent").selectOption("support");
  await page.getByRole("button", { name: "Create task" }).click();
  await expect(page.locator("main").getByRole("alert")).toContainText("Select at least one tool");
  await page.getByLabel("Catalog (catalog)").check();
  await page.getByRole("button", { name: "Create task" }).click();
  const receipt = page.getByRole("status");
  await expect(receipt.getByRole("heading")).toHaveText("Issued token");
  const token = await receipt.locator("pre").innerText();
  const task = (await receipt.locator(".meta").innerText()).split(" ")[1];
  expect(token.startsWith("kwt_")).toBe(true);
  expect(page.url()).not.toContain("kwt_");
  expect((await page.context().cookies()).some(c => c.value.includes("kwt_"))).toBe(false);
  await page.reload();
  await expect(page.getByRole("heading", { name: "Issued token" })).toHaveCount(0);
  const headers = { Authorization: "Bearer " + token };
  const call = (name?: string, order_id?: string) => request.post(proxy + "/mcp", {
    headers, maxRedirects: 0,
    data: { jsonrpc: "2.0", id: 1, method: name ? "tools/call" : "tools/list",
      params: name ? { name, arguments: { order_id } } : {} },
  });
  const list = await (await call()).json();
  expect(list.result.tools.map((t: { name: string }) => t.name).sort()).toEqual(["catalog__lookup_order", "catalog__refund_order"]);
  const lookup = await (await call("catalog__lookup_order", "1042")).json();
  expect(lookup.result.content[0].text).toContain("Ada Lovelace");
  await page.goto("/approvals");
  for (const decision of ["Approve", "Deny"]) {
    const id = randomUUID();
    const pending = call("catalog__refund_order", id);
    const item = page.getByRole("article").filter({ hasText: id });
    await expect(item).toBeVisible({ timeout: 12000 });
    await item.getByLabel("Comment").fill("review " + id);
    await item.getByRole("button", { name: decision }).click();
    await expect(item).toHaveCount(0);
    const { result } = await (await pending).json();
    expect(result.isError).toBe(decision === "Deny");
    expect(result.content[0].text).toContain(decision === "Approve" ? "refunded" : "denied");
    await page.getByRole("link", { name: "Recent activity" }).click();
    await expect(item).toContainText(decision === "Approve" ? "approved" : "rejected");
    await page.getByRole("link", { name: "Pending", exact: true }).click();
  }
  await page.goto("/tasks");
  const row = page.getByRole("article").filter({ hasText: task });
  await row.getByRole("button", { name: "Revoke" }).click();
  await expect(row).toContainText("revoked");
  expect((await call()).status()).toBe(401);
  await page.goto("/audit");
  await expect(page.getByRole("status")).toContainText("Chain intact");
  const latest = page.locator("details").first();
  await latest.locator("summary").click();
  await expect(latest.locator("pre")).toContainText(task);
});

test("agent and fixture tool registration, write-only secrets and deletion", async ({ page }) => {
  await signIn(page);
  const id = "e2e-" + randomUUID();
  for (const kind of ["agent", "tool"]) {
    await page.goto("/" + kind + "s");
    await page.locator("#" + kind + "-id").fill(id);
    await page.locator("#" + kind + "-name").fill("Browser fixture");
    if (kind === "tool") await page.locator("#secret").fill('{"kw_demo":"fake"}');
    await page.getByRole("button", { name: "Save " + kind }).click();
    const row = page.getByRole("article").filter({ hasText: id });
    await expect(row).toBeVisible();
    await expect(row).not.toContainText("kw_demo");
    await row.getByRole("button", { name: "Delete" }).click();
    await expect(row).toHaveCount(0);
  }
});

test("policy JSON and Rego edits preserve invalid drafts and create immutable versions", async ({ page, request }) => {
  await signIn(page);
  await page.goto("/policy");
  const editor = page.locator("#document");
  const original = await editor.inputValue();
  expect(JSON.parse(original).rules).toBeTruthy();
  const apply = page.getByRole("button", { name: "Apply policy" });
  await editor.fill("{");
  await apply.click();
  await expect(page.locator("main").getByRole("alert")).toContainText("JSON");
  await expect(editor).toHaveValue("{");
  await page.locator("#mode").selectOption("rego");
  await editor.fill("invalid rego");
  await apply.click();
  await expect(page.locator("main").getByRole("alert")).not.toContainText("JSON");
  await expect(page.locator("main").getByRole("alert")).toBeVisible();
  await expect(apply).toBeEnabled();
  await expect(editor).toHaveValue("invalid rego");
  const moduleText = 'package keywarden\nimport rego.v1\ndecision := {"effect":"deny","rule_id":"browser-test"}';
  let restored = false;
  try {
    await editor.fill(moduleText);
    await apply.click();
    await expect(page.locator("details").first()).toContainText("browser-test");
    await page.locator("#mode").selectOption("json");
    await editor.fill(original);
    await apply.click();
    await expect(page.locator("details").first()).toContainText("orders-read");
    restored = true;
  } finally {
    if (!restored) {
      const response = await request.post(proxy + "/v1/policies", {
        headers: admin, data: JSON.parse(original), maxRedirects: 0,
      });
      expect(response.ok()).toBeTruthy();
    }
  }
});

test("mobile landing and all operator screens remain accessible", async ({ page }) => {
  test.setTimeout(60000);
  await page.setViewportSize({ width: 390, height: 844 });
  const errors: string[] = [];
  page.on("pageerror", e => errors.push(e.message));
  for (const path of ["/", "/login", "/approvals", "/agents", "/tools", "/policy", "/tasks", "/audit"]) {
    if (path === "/approvals") await signIn(page);
    else await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    for (const width of [360, 768, 1024, 1440, 390]) {
      await page.setViewportSize({ width, height: 844 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(width);
    }
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21aa"]).analyze();
    for (const v of violations) errors.push(path + " " + v.id + " " + v.nodes.map(n => n.target.join(" ")).join(", "));
  }
  expect(errors).toEqual([]);
});

test("a down proxy renders an actionable error", async ({ page }) => {
  await signIn(page, down);
  await expect(page.getByRole("heading", { name: "Proxy unreachable" })).toBeVisible();
});
