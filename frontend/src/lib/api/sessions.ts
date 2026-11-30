import { apiFetch } from "./http";

/** One signed-in device, as returned by GET /auth/sessions. */
export interface AccountSession {
  id: string;
  deviceType: "desktop" | "mobile" | "tablet" | "unknown";
  /** "Mac", "iPhone", "Windows PC", "Android phone", ... */
  deviceName: string;
  os?: string;
  browser?: string;
  ip?: string;
  /** Approximate, from the network ("Dhaka, Bangladesh"). Never GPS. */
  location?: string;
  createdAt: string;
  lastActiveAt: string;
  expiresAt: string;
  /** The device making this request. */
  current: boolean;
  activeNow: boolean;
}

interface SessionsResponse {
  sessions: AccountSession[];
  activityIntervalSeconds: number;
}

export const sessionsApi = {
  /** GET /auth/sessions. This device first, then by last activity. */
  list: () => apiFetch<SessionsResponse>("/auth/sessions"),

  /** DELETE /auth/sessions/{id}. The device loses access on its next request. */
  revoke: (id: string) =>
    apiFetch<void>(`/auth/sessions/${encodeURIComponent(id)}`, {
      method: "DELETE",
    }),

  /** POST /auth/sessions/revoke-others. Signs out every device but this one. */
  revokeOthers: () =>
    apiFetch<{ revoked: number }>("/auth/sessions/revoke-others", {
      method: "POST",
    }),
};
