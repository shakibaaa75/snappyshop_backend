"use client";

import { usePathname } from "next/navigation";
import { createContext, useContext, useState, type ReactNode } from "react";
import { QueryClientProvider, useQuery } from "@tanstack/react-query";
import { makeQueryClient } from "@/lib/query/client";
import { landing, sections, teamApi, type Membership } from "@/lib/api/team";


const OwnerContext = createContext(false);
const MembershipContext = createContext<Membership | null>(null);
export const useActiveMembership = () => useContext(MembershipContext);

export function useStoreAccess() {
  const owner = useContext(OwnerContext);
  const access = useActiveMembership()?.permissions ?? [];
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

function ActiveWorkspace({store: initial, stores, children}: {store: Membership; stores: Membership[]; children: ReactNode}) {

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

  return <MembershipContext.Provider value={store}>
    <PermissionCache key={(store.permissions ?? []).slice().sort().join("|")}>
      {memberships.data.length > 1 && <div className="border-b bg-white px-4 py-3 lg:pl-36">
        <StorePicker stores={memberships.data} active={store}/>
      </div>}
      {children}
    </PermissionCache>
  </MembershipContext.Provider>;
}

export function StorePageAccess({children}: {children: ReactNode}) {
  const path = usePathname();
  const store = useActiveMembership();
  const owner = useOwnerWorkspace();
  const can = useStoreAccess();
  if (owner) return <>{children}</>;
  if (!store) return null;
  const base = `/seller/${store.slug}/`;
  const route = path.startsWith(base) ? path.slice(base.length) : "";
  const allowed = sections(store).some(([section]) => route === section || route.startsWith(section + "/"));
  const required = route === "products/new" ? ["products.create", "inventory.manage"]
    : /^products\/[^/]+\/edit$/.test(route) ? ["products.update", "inventory.manage"] : [];
  return allowed && can(...required) ? <>{children}</>
    : <p role="status" className="rounded-xl border bg-card p-5 text-sm">Your role does not include access to this page.</p>;
}

export function StoreWorkspace({store, stores, owner, children}: {
  store: Membership; stores: Membership[]; owner: boolean; children: ReactNode;
}) {
  // Existing seller queries and optimistic updates use unscoped keys. Give
  // each authenticated account/store pair its own cache (keyed by the layout).
  const [client] = useState(makeQueryClient);
  return <OwnerContext.Provider value={owner}><QueryClientProvider client={client}>
    <ActiveWorkspace store={store} stores={stores}>{children}</ActiveWorkspace>
  </QueryClientProvider></OwnerContext.Provider>;
}
