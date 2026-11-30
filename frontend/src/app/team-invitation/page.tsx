"use client";

import { useEffect, useState } from "react";
import { authApi } from "@/lib/api/auth";
import { ApiError } from "@/lib/api/http";
import { teamApi, landing } from "@/lib/api/team";

const storageKey = "snappyshop:pending-team-invite";

export default function InvitationPage() {
  const [invite, setInvite] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [switchAccount, setSwitchAccount] = useState(false);
  const [login, setLogin] = useState(false);
  useEffect(() => {
    let value = window.location.hash.slice(1);
    try {
      value ||= sessionStorage.getItem(storageKey) ?? "";
      if (/^[a-f0-9]{32}\.[A-Za-z0-9_-]{43}$/.test(value)) {
        sessionStorage.setItem(storageKey, value);
        history.replaceState(null, "", location.pathname);
      }
    } catch { /* The fragment still works with storage disabled. */ }
    setInvite(/^[a-f0-9]{32}\.[A-Za-z0-9_-]{43}$/.test(value) ? value : "");
  }, []);

  async function accept() {
    if (!invite || busy) return;
    setBusy(true);
    setMessage("");
    try {
      const [store, token] = invite.split(".");
      const {slug} = await teamApi.accept(store, token);
      try { sessionStorage.removeItem(storageKey); } catch {}
      const stores = await teamApi.stores().catch(() => []);
      const active = stores.find(s => s.id === store);
      location.replace(active ? landing(active) : `/seller/${encodeURIComponent(slug)}/dashboard`);
    } catch (error) {
      setSwitchAccount(error instanceof ApiError && error.status === 403);
      setLogin(error instanceof ApiError && error.status === 401);
      setMessage(error instanceof ApiError && error.status === 401 ? "Sign in with the email address that received this invitation."
        : error instanceof Error ? error.message : "Could not accept this invitation.");
    } finally { setBusy(false); }
  }

  return <main className="mx-auto mt-16 max-w-md px-4"><section className="rounded-2xl border bg-white p-6">
    <h1 className="text-2xl font-semibold">Join a store team</h1>
    <p className="my-4 text-sm text-neutral-600">{invite === "" ? "Open the complete invitation link from your email." : "Accept the invitation using your SnappyShop account."}</p>
    {message && <p role="status" className="mb-4 text-sm">{message}</p>}
    {login ? <div className="flex flex-wrap gap-4 text-sm font-medium text-blue-700">
      <a href="/login?next=/team-invitation">Sign in</a><a href="/register?next=/team-invitation">Create account</a></div>
      : <button disabled={!invite || busy} onClick={accept} className="rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white disabled:opacity-50">{busy ? "Joining…" : "Accept invitation"}</button>}
    {switchAccount && <button disabled={busy} className="ml-3 text-sm underline" onClick={async () => {
      setBusy(true);
      try { await authApi.logout(); location.assign("/login?next=/team-invitation"); }
      catch { setMessage("Could not sign out. Try again."); setBusy(false); }
    }}>Use another account</button>}
  </section></main>;
}
