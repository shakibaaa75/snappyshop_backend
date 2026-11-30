"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Laptop,
  Loader2,
  LogOut,
  MonitorSmartphone,
  Smartphone,
  Tablet,
  type LucideIcon,
} from "lucide-react";
import { sessionsApi, type AccountSession } from "@/lib/api/sessions";
import { getApiErrorMessage } from "@/lib/api/form-errors";
import { qk } from "@/lib/query/keys";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { cn } from "@/lib/utils";

const ICONS: Record<AccountSession["deviceType"], LucideIcon> = {
  desktop: Laptop,
  mobile: Smartphone,
  tablet: Tablet,
  unknown: MonitorSmartphone,
};

const rtf = new Intl.RelativeTimeFormat("en", { numeric: "always" });

/** "2 hours ago", "3 days ago". */
export function timeAgo(iso: string, now: number): string {
  const seconds = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000));
  const steps: [Intl.RelativeTimeFormatUnit, number][] = [
    ["year", 365 * 24 * 3600],
    ["month", 30 * 24 * 3600],
    ["week", 7 * 24 * 3600],
    ["day", 24 * 3600],
    ["hour", 3600],
    ["minute", 60],
  ];
  for (const [unit, size] of steps) {
    if (seconds >= size) return rtf.format(-Math.floor(seconds / size), unit);
  }
  return "just now";
}

function signedInLabel(iso: string) {
  return new Date(iso).toLocaleDateString("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
  });
}

/**
 * Devices & sessions: every device signed in to this account, with a way to
 * sign one out or all the others. Used by the seller settings section and
 * the buyer account settings page; the parent supplies the card around it.
 */
export function DevicesSessions() {
  const qc = useQueryClient();
  const [now, setNow] = useState(() => Date.now());
  const [confirmAll, setConfirmAll] = useState(false);
  const [message, setMessage] = useState("");

  // Keep "2 minutes ago" honest while the page stays open.
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(t);
  }, []);

  const query = useQuery({
    queryKey: qk.auth.sessions,
    queryFn: sessionsApi.list,
    refetchInterval: 60_000,
    refetchOnWindowFocus: true,
    retry: false,
  });

  const revoke = useMutation({
    mutationFn: (s: AccountSession) => sessionsApi.revoke(s.id),
    onSuccess: (_, s) => {
      setMessage(`${s.deviceName} was signed out.`);
      qc.setQueryData(qk.auth.sessions, (old: typeof query.data) =>
        old ? { ...old, sessions: old.sessions.filter((x) => x.id !== s.id) } : old,
      );
    },
    onError: (err) =>
      setMessage(getApiErrorMessage(err, "Could not sign that device out. Please try again.")),
    onSettled: () => qc.invalidateQueries({ queryKey: qk.auth.sessions }),
  });

  const revokeOthers = useMutation({
    mutationFn: sessionsApi.revokeOthers,
    onSuccess: ({ revoked }) => {
      setConfirmAll(false);
      setMessage(
        revoked === 0
          ? "No other devices were signed in."
          : `Signed out of ${revoked} other ${revoked === 1 ? "device" : "devices"}.`,
      );
      qc.setQueryData(qk.auth.sessions, (old: typeof query.data) =>
        old ? { ...old, sessions: old.sessions.filter((x) => x.current) } : old,
      );
    },
    onError: (err) =>
      setMessage(getApiErrorMessage(err, "Could not sign out the other devices. Please try again.")),
    onSettled: () => qc.invalidateQueries({ queryKey: qk.auth.sessions }),
  });

  if (query.isLoading) {
    return (
      <div className="space-y-3" aria-busy="true">
        <Skeleton className="h-20 rounded-xl" />
        <Skeleton className="h-20 rounded-xl" />
      </div>
    );
  }

  if (query.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {getApiErrorMessage(query.error, "Could not load your devices.")}
      </p>
    );
  }

  const sessions = query.data?.sessions ?? [];
  const others = sessions.filter((s) => !s.current);

  return (
    <div>
      <ul className="divide-y divide-border">
        {sessions.map((s) => {
          const Icon = ICONS[s.deviceType] ?? MonitorSmartphone;
          const detail = [s.browser, s.os].filter(Boolean).join(" · ");
          const pending = revoke.isPending && revoke.variables?.id === s.id;
          return (
            <li key={s.id} className="flex items-start gap-3 py-4 first:pt-0 last:pb-0">
              <span
                className="mt-0.5 flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-muted"
                aria-hidden="true"
              >
                <Icon className="h-5 w-5 text-muted-foreground" />
              </span>
              <div className="min-w-0 flex-1">
                <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm font-medium">
                  {s.deviceName}
                  {s.current && (
                    <span className="rounded-full bg-[#0C68F6]/10 px-2 py-0.5 text-xs font-medium text-[#0C68F6]">
                      Current device
                    </span>
                  )}
                </p>
                {detail && <p className="text-sm text-muted-foreground">{detail}</p>}
                <p className="text-sm">
                  {s.activeNow ? (
                    <span className="inline-flex items-center gap-1.5 text-emerald-700">
                      <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
                      Active now
                    </span>
                  ) : (
                    <span className="text-muted-foreground">
                      Last active {timeAgo(s.lastActiveAt, now)}
                    </span>
                  )}
                </p>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {[s.location, s.ip, `Signed in ${signedInLabel(s.createdAt)}`]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              </div>
              {!s.current && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={pending || revokeOthers.isPending}
                  onClick={() => {
                    setMessage("");
                    revoke.mutate(s);
                  }}
                  aria-label={`Sign out ${s.deviceName}${detail ? ` (${detail})` : ""}`}
                >
                  {pending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                  Sign out
                </Button>
              )}
            </li>
          );
        })}
      </ul>

      <div className="mt-5 border-t border-border pt-5">
        {others.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No other devices are signed in to your account.
          </p>
        ) : confirmAll ? (
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <p className="text-sm sm:flex-1">
              Sign out of {others.length} other {others.length === 1 ? "device" : "devices"}?
              You’ll stay signed in here.
            </p>
            <div className="flex gap-2">
              <Button
                type="button"
                variant="destructive"
                size="sm"
                disabled={revokeOthers.isPending}
                onClick={() => {
                  setMessage("");
                  revokeOthers.mutate();
                }}
              >
                {revokeOthers.isPending ? <Loader2 className="animate-spin" aria-hidden="true" /> : null}
                Sign out
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={revokeOthers.isPending}
                onClick={() => setConfirmAll(false)}
              >
                Cancel
              </Button>
            </div>
          </div>
        ) : (
          <Button type="button" variant="outline" onClick={() => setConfirmAll(true)}>
            <LogOut aria-hidden="true" />
            Sign out of all other devices
          </Button>
        )}
        <p
          role="status"
          aria-live="polite"
          className={cn("text-sm", message ? "mt-3" : "sr-only")}
        >
          {message}
        </p>
        <p className="mt-3 text-xs text-muted-foreground">
          Locations are approximate and based on the network, not GPS. If you don’t
          recognise a device, sign it out and change your password.
        </p>
      </div>
    </div>
  );
}
