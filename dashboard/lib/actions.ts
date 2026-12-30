"use server";

import { revalidatePath } from "next/cache";
import { redirect } from "next/navigation";
import { kw, KwError, loadMeta } from "@/lib/api";
import { isSlug, isUUID, policyInput, taskInput } from "@/lib/forms";
import { clearSession, passwordMatches, requireSession, startSession } from "@/lib/session";

function checkedId(path: string, form: FormData, check: (id: string) => boolean) {
  const id = String(form.get("id") ?? "");
  if (!check(id)) fail(path, new KwError("Invalid identifier"));
  return id;
}

function fail(path: string, err: unknown): never {
  const message = err instanceof KwError ? err.message : "request failed";
  redirect(`${path}?error=${encodeURIComponent(message)}`);
}

export async function login(formData: FormData) {
  const password = String(formData.get("password") ?? "");
  if (!passwordMatches(password)) {
    redirect("/login?error=" + encodeURIComponent("Wrong password"));
  }
  await startSession();
  redirect("/approvals");
}

export async function logout() {
  await clearSession();
  redirect("/login");
}

export async function createTask(form: FormData) {
  await requireSession();
  const input = taskInput(form);
  if (!input.body) return { error: input.error };
  try {
    const { token, task } = await kw<{ token: string; task: {id: string} }>("/v1/tasks", {
      method: "POST",
      body: JSON.stringify(input.body),
    });
    revalidatePath("/tasks");
    return { token, id: task.id };
  } catch (err) {
    return { error: err instanceof KwError ? err.message : "Task creation failed. Refresh to check the task list." };
  }
}

export async function revokeTask(formData: FormData) {
  await requireSession();
  const id = checkedId("/tasks", formData, isUUID);
  try {
    await kw(`/v1/tasks/${id}/revoke`, { method: "POST" });
  } catch (err) {
    fail("/tasks", err);
  }
  revalidatePath("/tasks");
}

export async function decide(formData: FormData) {
  await requireSession();
  const id = checkedId("/approvals", formData, isUUID);
  const decision = String(formData.get("decision") ?? "");
  const comment = String(formData.get("comment") ?? "");
  try {
    await kw(`/v1/approvals/${id}`, {
      method: "POST",
      body: JSON.stringify({ decision, comment }),
    });
  } catch (err) {
    fail("/approvals", err);
  }
  revalidatePath("/approvals");
}

export async function createAgent(formData: FormData) {
  await requireSession();
  await rejectIfLocked("/agents");
  try {
    await kw("/v1/agents", {
      method: "POST",
      body: JSON.stringify({
        id: String(formData.get("id") ?? "").trim(),
        name: String(formData.get("name") ?? "").trim(),
      }),
    });
  } catch (err) {
    fail("/agents", err);
  }
  revalidatePath("/agents");
}

export async function deleteAgent(formData: FormData) {
  await requireSession();
  await rejectIfLocked("/agents");
  const id = checkedId("/agents", formData, isSlug);
  try {
    await kw(`/v1/agents/${id}`, { method: "DELETE" });
  } catch (err) {
    fail("/agents", err);
  }
  revalidatePath("/agents");
}

export async function createTool(formData: FormData) {
  await requireSession();
  await rejectIfLocked("/tools");
  let config: unknown;
  let secret: unknown;
  try {
    config = JSON.parse(String(formData.get("config") ?? "{}"));
    secret = JSON.parse(String(formData.get("secret") ?? ""));
  } catch {
    fail("/tools", new KwError("config and secret must be JSON"));
  }
  try {
    await kw("/v1/tools", {
      method: "POST",
      body: JSON.stringify({
        id: String(formData.get("id") ?? "").trim(),
        name: String(formData.get("name") ?? "").trim(),
        kind: String(formData.get("kind") ?? ""),
        config,
        secret,
      }),
    });
  } catch (err) {
    fail("/tools", err);
  }
  revalidatePath("/tools");
}

export async function deleteTool(formData: FormData) {
  await requireSession();
  await rejectIfLocked("/tools");
  const id = checkedId("/tools", formData, isSlug);
  try {
    await kw(`/v1/tools/${id}`, { method: "DELETE" });
  } catch (err) {
    fail("/tools", err);
  }
  revalidatePath("/tools");
}

export async function applyPolicy(form: FormData) {
  await requireSession();
  await rejectIfLocked("/policy");
  const input = policyInput(form);
  if (input.error !== undefined) return input.error;
  try {
    await kw("/v1/policies", { method: "POST", body: input.body });
  } catch (err) {
    return err instanceof KwError ? err.message : "Could not apply policy. Check the active version before retrying.";
  }
  revalidatePath("/policy");
  return null;
}

async function rejectIfLocked(path: string) {
  const meta = await loadMeta();
  if (meta.demo_lock) {
    fail(path, new KwError("the hosted demo does not accept this change"));
  }
}
