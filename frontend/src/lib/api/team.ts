import { apiFetch } from "./http";

export interface Membership {
  id: string;
  slug: string;
  name: string;
  role: string;
  permissions: string[] | null;
}
export interface Grant { role: string; name?: string; permissions?: string[] }
export interface Member {
  id: string; name: string; avatar: string; email: string; grant: Grant;
  joined: string; lastActive: string | null; status: string;
}
export interface Invitation { id: string; email: string; grant: Grant; expires: string }
export interface Team {
  members: Member[]; invitations: Invitation[] | null; roles: Record<string, string[]>;
  permissions: string[]; access: string[]; limit: number;
}
export type Change =
  | {action: "invite"; email: string; grant: Grant}
  | {action: "role"; id: string; grant: Grant}
  | {action: "suspend" | "restore" | "remove" | "resend" | "cancel"; id: string};

export interface InvitePreview {
  store: string; email: string; role: string; permissions: string[] | null; accountExists: boolean;
}

export const teamApi = {
  stores: () => apiFetch<Membership[]>("/my-stores"),
  list: () => apiFetch<Team>("/seller/team"),
  change: (body: Change) => apiFetch<void>("/seller/team", {method: "POST", body}),
  accept: (store: string, token: string) => apiFetch<{slug: string}>(
    `/team-invitations/${encodeURIComponent(store)}/accept`, {method: "POST", body: {token}}),
  preview: (store: string, token: string) => apiFetch<InvitePreview>(
    `/team-invitations/${encodeURIComponent(store)}/preview`, {method: "POST", body: {token}, skipRefresh: true}),
  signup: (store: string, body: {token: string; name: string; password: string; confirmPassword: string}) =>
    apiFetch<{slug: string}>(`/team-invitations/${encodeURIComponent(store)}/signup`,
      {method: "POST", body, skipRefresh: true}),
};

export function rights(grant: Grant, data: Team) {
  if (grant.role === "Store owner") return data.permissions;
  return grant.role === "Custom role" ? grant.permissions ?? [] : data.roles[grant.role] ?? [];
}

export function sections(store: Membership) {
  const permissions = store.permissions ?? [];
  return [
    ["dashboard", "Dashboard", "dashboard.view"],
    ["products", "Products", "products.view"],
    ["orders", "Orders", "orders.view"],
    ["reviews", "Reviews", "reviews.view"],
    ["analytics", "Analytics", "analytics.view"],
    ["store-design", "Store design", "storefront.edit"],
    ...(permissions.includes("subscription.manage") ? [["try-the-look", "Try the Look", "products.view"]] : []),
    ["couriers", "Couriers", "couriers.manage"],
    ["subscription", "Subscription", "subscription.manage"],
    ["settings/domains", "Domains", "domains.manage"],
    ["settings/team-permissions", "Team & permissions", "team.invite", "team.update", "team.remove"],
  ].filter(([, , ...keys]) => keys.some(key => permissions.includes(key)));
}

export function landing(store: Membership) {
  return `/seller/${encodeURIComponent(store.slug)}/${sections(store)[0]?.[0] ?? "dashboard"}`;
}

/** Where a seller-role account with no store of its own should land: the first store it belongs to. */
export async function teamHome(): Promise<string | null> {
  const stores = await teamApi.stores().catch(() => []);
  return stores.length ? landing(stores[0]) : null;
}
