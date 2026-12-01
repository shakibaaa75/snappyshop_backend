"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { createContext, useContext, useState, type ReactNode } from "react";
import { QueryClientProvider, useQuery } from "@tanstack/react-query";
import { makeQueryClient } from "@/lib/query/client";
import { landing, sections, teamApi, type Membership } from "@/lib/api/team";
import { sellerOrders } from "@/lib/api/orders";

const OwnerContext = createContext(false);
const AccessContext = createContext<readonly string[]>([]);

export function useStoreAccess() {
  const owner = useContext(OwnerContext);
  const access = useContext(AccessContext);
  return (...required: string[]) => owner || required.every(p => access.includes(p));
}
export const useOwnerWorkspace = () => useContext(OwnerContext);

function StorePicker({stores, active}: {stores: Membership[]; active: Membership}) {
  return <label className="flex min-w-0 items-center gap-3 text-sm">
    <span className="shrink-0 font-medium">Active store</span>
    <select aria-label="Active store" value={active.id} className="max-w-full min-w-0 rounded-lg border bg-white px-3 py-2"
      onChange={event => {
        const selected = stores.find(s => s.id === event.target.value);
        if (selected) window.location.assign(landing(selected));
      }}>
      {stores.map(s => <option key={s.id} value={s.id}>{s.name || s.slug} — {s.role}</option>)}
    </select>
  </label>;
}

function PermissionCache({children}: {children: ReactNode}) {
  const [client] = useState(makeQueryClient);
  return <QueryClientProvider client={client}>{children}</QueryClientProvider>;
}

function Overview() {
  const stats = useQuery({queryKey: ["team-dashboard"], queryFn: () => sellerOrders.stats()});
  if (stats.isPending) return <p>Loading dashboard…</p>;
  if (!stats.data || stats.isError) return <p role="alert">Could not load store activity.</p>;
  return <section><h1 className="mb-5 text-2xl font-semibold">Dashboard</h1>
    <dl className="grid gap-3 sm:grid-cols-3">{[
      ["Orders", stats.data.orderCount], ["Pending", stats.data.pendingCount], ["Delivered", stats.data.deliveredCount],
    ].map(([label, value]) => <div className="rounded-xl border p-5" key={label}><dt className="text-sm text-neutral-600">{label}</dt>
      <dd className="mt-2 text-2xl font-semibold">{value}</dd></div>)}</dl>
  </section>;
}

function MemberWorkspace({store: initial, stores, children}: {store: Membership; stores: Membership[]; children: ReactNode}) {
  const path = usePathname();
  const memberships = useQuery({
    queryKey: ["my-stores"], queryFn: teamApi.stores, initialData: stores,
    refetchOnWindowFocus: "always", refetchInterval: 30000, retry: false,
  });
  const store = memberships.data.find(s => s.id === initial.id && s.slug === initial.slug);
  if (memberships.isError || !store) return <main className="mx-auto max-w-xl p-8">
    <p role="alert">{store ? "Could not verify store access." : "You no longer have access to this store."}</p>
    {/* Full page load on purpose: resets cached store/permission state. */}
    {/* eslint-disable-next-line @next/next/no-html-link-for-pages */}
    <a className="mt-4 inline-block underline" href="/seller/dashboard">Return to your stores</a></main>;

  const base = `/seller/${store.slug}/`;
  const route = path.slice(base.length);
  const links = sections(store);
  const match = links.find(([section]) => route === section || route.startsWith(section + "/"));
  const access = store.permissions ?? [];
  const required = route === "products/new" ? ["products.create", "inventory.manage"]
    : /^products\/[^/]+\/edit$/.test(route) ? ["products.update", "inventory.manage"] : [];
  return <div className="min-h-screen bg-white text-neutral-950">
    <header className="border-b"><div className="mx-auto flex max-w-screen-xl flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-8">
      <StorePicker stores={memberships.data} active={store}/>
      <Link href="/account" className="text-sm underline">My account</Link>
    </div></header>
    <div className="mx-auto grid max-w-screen-xl gap-6 px-4 py-5 sm:px-8 lg:grid-cols-[12rem_minmax(0,1fr)]">
      <nav aria-label="Store navigation" className="flex gap-1 overflow-x-auto lg:block">
        {links.map(([section, label]) => <Link key={section} href={base + section}
          aria-current={match?.[0] === section ? "page" : undefined}
          className="block whitespace-nowrap rounded-lg px-3 py-2 text-sm aria-[current=page]:bg-neutral-100 aria-[current=page]:font-semibold">{label}</Link>)}
      </nav>
      <main className="min-w-0"><AccessContext.Provider value={access}><PermissionCache key={access.slice().sort().join("|")}>{!match || !required.every(p => access.includes(p))
        ? <p className="rounded-xl border p-5 text-sm">Your role does not include access to this page.</p>
        : route === "dashboard" ? <Overview/> : children}</PermissionCache></AccessContext.Provider></main>
    </div>
  </div>;
}

export function StoreWorkspace({store, stores, owner, children}: {
  store: Membership; stores: Membership[]; owner: boolean; children: ReactNode;
}) {
  // Existing seller queries and optimistic updates use unscoped keys. Give
  // each authenticated account/store pair its own cache (keyed by the layout).
  const [client] = useState(makeQueryClient);
  return <OwnerContext.Provider value={owner}><QueryClientProvider client={client}>
    {owner ? <>{stores.length > 1 && <div className="border-b bg-white px-4 py-3 lg:pl-36">
      <StorePicker stores={stores} active={store}/></div>}{children}</>
      : <MemberWorkspace store={store} stores={stores}>{children}</MemberWorkspace>}
  </QueryClientProvider></OwnerContext.Provider>;
}
