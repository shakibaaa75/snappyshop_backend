"use client";

import { useEffect, useState } from "react";
import { authApi, type AuthUser } from "@/lib/api/auth";
import { ApiError } from "@/lib/api/http";
import { teamApi, landing, type InvitePreview } from "@/lib/api/team";

const storageKey = "snappyshop:pending-team-invite";
const pattern = /^[a-f0-9]{32}\.[A-Za-z0-9_-]{43}$/;

type Phase = "loading" | "invalid" | "ready";

export default function InvitationPage() {
  const [invite, setInvite] = useState<string | null>(null);
  const [phase, setPhase] = useState<Phase>("loading");
  const [info, setInfo] = useState<InvitePreview | null>(null);
  const [me, setMe] = useState<AuthUser | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [name, setName] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");

  useEffect(() => {
    let value = window.location.hash.slice(1);
    try {
      value ||= sessionStorage.getItem(storageKey) ?? "";
      if (pattern.test(value)) {
        sessionStorage.setItem(storageKey, value);
        history.replaceState(null, "", location.pathname);
      }
    } catch { /* The fragment still works with storage disabled. */ }
    if (!pattern.test(value)) { setPhase("invalid"); return; }
    setInvite(value);
    const [store, token] = value.split(".");
    let alive = true;
    (async () => {
      try {
        const [preview, user] = await Promise.all([
          teamApi.preview(store, token),
          authApi.me().catch(() => null),
        ]);
        if (!alive) return;
        setInfo(preview);
        setMe(user);
        setPhase("ready");
      } catch (error) {
        if (!alive) return;
        setPhase("invalid");
        if (error instanceof ApiError && error.status !== 404) setMessage(error.message);
      }
    })();
    return () => { alive = false; };
  }, []);

  async function enter(store: string, slug: string) {
    try { sessionStorage.removeItem(storageKey); } catch { /* ignore */ }
    const stores = await teamApi.stores().catch(() => []);
    const active = stores.find((s) => s.id === store);
    // Full navigation so the server layouts see the new session and role.
    location.replace(active ? landing(active) : `/seller/${encodeURIComponent(slug)}/dashboard`);
  }

  async function run(action: () => Promise<{ slug: string }>) {
    if (!invite || busy) return;
    setBusy(true);
    setMessage("");
    try {
      const { slug } = await action();
      await enter(invite.split(".")[0], slug);
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) { setPhase("invalid"); return; }
      setMessage(error instanceof Error ? error.message : "Could not accept this invitation.");
    } finally { setBusy(false); }
  }

  function signup(e: React.FormEvent) {
    e.preventDefault();
    if (!invite) return;
    const [store, token] = invite.split(".");
    if (password !== confirm) { setMessage("Passwords do not match."); return; }
    void run(() => teamApi.signup(store, { token, name, password, confirmPassword: confirm }));
  }

  function accept() {
    if (!invite) return;
    const [store, token] = invite.split(".");
    void run(() => teamApi.accept(store, token));
  }

  async function switchAccount() {
    setBusy(true);
    try { await authApi.logout(); location.assign("/team-invitation"); }
    catch { setMessage("Could not sign out. Try again."); setBusy(false); }
  }

  const same = !!(me && info && me.email.toLowerCase() === info.email.toLowerCase());
  const input = "w-full rounded-lg border px-3 py-2 text-sm";

  return <main className="mx-auto mt-16 max-w-md px-4"><section className="rounded-2xl border bg-white p-6">
    <h1 className="text-2xl font-semibold">Join a store team</h1>
    {phase === "loading" && <p className="my-4 text-sm text-neutral-600">Checking your invitation…</p>}
    {phase === "invalid" && <p role="status" className="my-4 text-sm text-neutral-600">
      {message || "This invitation is invalid or has expired. Ask the store owner to send a new one."}</p>}
    {phase === "ready" && info && <>
      <p className="my-4 text-sm text-neutral-600">
        You have been invited to <strong>{info.store || "a store"}</strong> as <strong>{info.role}</strong>.
        The invitation is for <strong>{info.email}</strong>.</p>
      {message && <p role="alert" className="mb-4 text-sm text-red-600">{message}</p>}

      {me && !same && <>
        <p className="mb-4 text-sm">You are signed in as {me.email}. Sign out to continue with {info.email}.</p>
        <button disabled={busy} onClick={switchAccount} className="rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white disabled:opacity-50">Use another account</button>
      </>}

      {me && same && <button disabled={busy} onClick={accept}
        className="rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white disabled:opacity-50">{busy ? "Joining…" : "Accept invitation"}</button>}

      {!me && info.accountExists && <>
        <p className="mb-4 text-sm">An account already exists for this email. Sign in to accept.</p>
        <a href="/login?next=/team-invitation" className="inline-block rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white">Sign in</a>
      </>}

      {!me && !info.accountExists && <form onSubmit={signup} className="space-y-3">
        <p className="text-sm text-neutral-600">Create a password to accept. Your access will match your role.</p>
        <label className="block text-sm">Your name
          <input className={input} value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" required minLength={2} maxLength={100} /></label>
        <label className="block text-sm">Email
          <input className={`${input} bg-neutral-50`} value={info.email} readOnly /></label>
        <label className="block text-sm">Password
          <input className={input} type="password" value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="new-password" required minLength={8} maxLength={128} /></label>
        <label className="block text-sm">Confirm password
          <input className={input} type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="new-password" required minLength={8} maxLength={128} /></label>
        <button disabled={busy} type="submit" className="rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white disabled:opacity-50">{busy ? "Creating account…" : "Create account & join"}</button>
      </form>}
    </>}
  </section></main>;
}
