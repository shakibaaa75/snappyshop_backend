"use client";

import { useEffect, useRef, useState } from "react";
import * as Dialog from "@radix-ui/react-dialog";
import { useQuery } from "@tanstack/react-query";
import { useParams } from "next/navigation";
import { X } from "lucide-react";
import { authApi } from "@/lib/api/auth";
import {
  rights,
  teamApi,
  type Change,
  type Grant,
  type Member,
  type Team,
} from "@/lib/api/team";

const field = "mt-1 block w-full rounded-lg border bg-white px-3 py-2 text-sm";
const secondary =
  "rounded-lg border px-3 py-2 text-sm font-medium hover:bg-neutral-50 disabled:opacity-50";
const primary =
  "rounded-lg bg-[#0C68F6] px-4 py-2 text-sm font-medium text-white disabled:opacity-50";

type Editor = { kind: "invite" } | { kind: "role"; member: Member };
type Confirmation = {
  title: string;
  detail: string;
  action: Change;
  label: string;
};

function grantName(grant: Grant) {
  return grant.name || grant.role;
}
function date(value: string | null) {
  if (!value || value.startsWith("0001-")) return "—";
  return new Date(value).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}
const permissionLabels: Record<string, string> = {
  "orders.update": "Update order status",
  "orders.confirm": "Confirm orders",
  "orders.cancel": "Cancel orders",
  "orders.refund": "Process refunds",
  "customers.fraud_check": "Check customer fraud history",
  "reviews.reply": "Reply to reviews",
  "storefront.edit": "Edit storefront",
  "storefront.publish": "Publish storefront",
  "team.invite": "Invite members",
  "team.update": "Edit roles and suspend access",
  "team.remove": "Remove members",
};
function label(key: string) {
  const [group, verb] = key.split(".");
  return (
    permissionLabels[key] ?? `${verb[0].toUpperCase() + verb.slice(1)} ${group}`
  );
}

function GrantForm({
  editor,
  team,
  pending,
  submit,
}: {
  editor: Editor;
  team: Team;
  pending: boolean;
  submit: (change: Change) => void;
}) {
  const initial = editor.kind === "role" ? editor.member.grant : undefined;
  const assignable = Object.keys(team.roles).filter((role) =>
    team.roles[role].every((p) => team.access.includes(p)),
  );
  const [role, setRole] = useState(
    initial?.role ??
      (assignable.includes("Support staff")
        ? "Support staff"
        : (assignable[0] ?? "Custom role")),
  );
  const [name, setName] = useState(initial?.name ?? "");
  const [permissions, setPermissions] = useState<string[]>(
    initial?.permissions ?? [],
  );
  const [email, setEmail] = useState("");
  const groups = [...new Set(team.permissions.map((p) => p.split(".")[0]))];
  return (
    <form
      className="mt-5 space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        const grant =
          role === "Custom role"
            ? { role, name: name.trim(), permissions }
            : { role };
        submit(
          editor.kind === "invite"
            ? { action: "invite", email: email.trim(), grant }
            : { action: "role", id: editor.member.id, grant },
        );
      }}
    >
      {editor.kind === "invite" && (
        <label className="block text-sm font-medium">
          Email address
          <input
            className={field}
            type="email"
            autoComplete="email"
            maxLength={254}
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </label>
      )}
      <label className="block text-sm font-medium">
        Assigned role
        <select
          className={field}
          value={role}
          onChange={(e) => {
            if (e.target.value === "Custom role" && role !== "Custom role")
              setPermissions(team.roles[role] ?? []);
            setRole(e.target.value);
          }}
        >
          {[...assignable, "Custom role"].map((r) => (
            <option key={r}>{r}</option>
          ))}
        </select>
      </label>
      {role === "Custom role" && (
        <>
          <label className="block text-sm font-medium">
            Role name
            <input
              required
              maxLength={64}
              placeholder="Order Assistant"
              className={field}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
          <div className="grid gap-4 sm:grid-cols-2">
            {groups.map((group) => (
              <fieldset key={group} className="rounded-lg border px-3 pb-3">
                <legend className="px-1 text-sm font-semibold capitalize">
                  {group}
                </legend>
                {team.permissions
                  .filter((p) => p.startsWith(group + "."))
                  .map((p) => (
                    <label
                      key={p}
                      className="mt-2 flex items-start gap-2 text-sm"
                    >
                      <input
                        type="checkbox"
                        className="mt-1 accent-[#0C68F6]"
                        disabled={!team.access.includes(p)}
                        checked={permissions.includes(p)}
                        onChange={(e) =>
                          setPermissions((current) =>
                            e.target.checked
                              ? [...current, p]
                              : current.filter((x) => x !== p),
                          )
                        }
                      />
                      {label(p)}
                    </label>
                  ))}
              </fieldset>
            ))}
          </div>
        </>
      )}
      <button
        className={primary}
        disabled={pending || (role === "Custom role" && !name.trim())}
      >
        {pending
          ? "Saving…"
          : editor.kind === "invite"
            ? "Send invitation"
            : "Save role"}
      </button>
    </form>
  );
}

export default function TeamPermissionsPage() {
  const { slug } = useParams<{ slug: string }>();
  const roster = useQuery({
    queryKey: ["seller", slug, "team"],
    queryFn: teamApi.list,
    retry: false,
    refetchInterval: 30000,
  });
  const account = useQuery({
    queryKey: ["auth", "me"],
    queryFn: authApi.me,
    retry: false,
  });
  const [editor, setEditor] = useState<Editor | null>(null);
  const [confirmation, setConfirmation] = useState<Confirmation | null>(null);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [notice, setNotice] = useState("");
  const lock = useRef(false);
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 15000);
    return () => clearInterval(timer);
  }, []);

  function close() {
    setEditor(null);
    setConfirmation(null);
    setError("");
  }
  async function change(body: Change) {
    if (lock.current) return;
    lock.current = true;
    setPending(true);
    setError("");
    setNotice("");
    try {
      await teamApi.change(body);
      close();
      const messages: Record<Change["action"], string> = {
        invite: "Invitation sent.",
        resend: "New invitation sent.",
        cancel: "Invitation cancelled.",
        remove: "Member removed.",
        suspend: "Access suspended.",
        restore: "Access restored.",
        role: "Role updated.",
      };
      setNotice(messages[body.action]);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not save the change.");
    } finally {
      await roster.refetch();
      lock.current = false;
      setPending(false);
    }
  }

  if (roster.isPending) return <p role="status">Loading team…</p>;
  if (!roster.data || roster.isError)
    return (
      <div role="alert">
        <p>{roster.error?.message || "Could not load the team."}</p>
        <button className={secondary} onClick={() => void roster.refetch()}>
          Retry
        </button>
      </div>
    );
  const team = roster.data;
  const invitations = team.invitations ?? [];
  const seats =
    team.members.filter((m) => m.grant.role !== "Store owner").length +
    invitations.filter((i) => Date.parse(i.expires) > now).length;
  const can = (p: string) => team.access.includes(p);
  const covers = (g: Grant) =>
    g.role !== "Store owner" && rights(g, team).every(can);
  const open = !!editor || !!confirmation;
  function confirm(
    title: string,
    detail: string,
    action: Change,
    text: string,
  ) {
    setError("");
    setConfirmation({ title, detail, action, label: text });
  }
  return (
    <section className="min-w-0 space-y-6 text-neutral-950">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            Team &amp; permissions
          </h1>
          <p className="mt-1 text-sm text-neutral-600">
            {seats} of {team.limit} team seats used. Pending invitations reserve
            a seat.
          </p>
        </div>
        {can("team.invite") && (
          <button
            className={primary}
            disabled={pending || seats >= team.limit}
            onClick={() => {
              setError("");
              setEditor({ kind: "invite" });
            }}
          >
            Invite member
          </button>
        )}
      </header>
      {notice && (
        <p role="status" className="text-sm">
          {notice}
        </p>
      )}
      {!open && error && (
        <p role="alert" className="text-sm text-red-700">
          {error}
        </p>
      )}
      <section className="overflow-hidden rounded-xl border">
        <h2 className="border-b px-4 py-3 font-semibold">
          Members ({team.members.length})
        </h2>
        <ul className="divide-y">
          {team.members.map((m) => {
            const manageable =
              !!account.data && account.data.id !== m.id && covers(m.grant);
            return (
              <li className="space-y-3 p-4" key={m.id}>
                <div className="flex items-center gap-3">
                  {m.avatar ? (
                    <img
                      src={m.avatar}
                      alt=""
                      className="h-10 w-10 rounded-full object-cover"
                    />
                  ) : (
                    <span
                      aria-hidden="true"
                      className="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-neutral-100 font-semibold"
                    >
                      {(m.name || m.email || "?")[0].toUpperCase()}
                    </span>
                  )}
                  <div className="min-w-0">
                    <p className="break-words font-medium">
                      {m.name || m.email}
                    </p>
                    <p className="break-all text-sm text-neutral-600">
                      {m.email}
                    </p>
                  </div>
                </div>
                <dl className="grid grid-cols-2 gap-3 text-sm xl:grid-cols-4">
                  {Object.entries({
                    Role: grantName(m.grant),
                    Status: m.status,
                    "Last active": date(m.lastActive),
                    Joined: date(m.joined),
                  }).map(([k, v]) => (
                    <div key={k}>
                      <dt className="text-xs text-neutral-500">{k}</dt>
                      <dd className="mt-1">{v}</dd>
                    </div>
                  ))}
                </dl>
                {manageable && (
                  <div className="flex flex-wrap gap-2">
                    {can("team.update") && (
                      <>
                        <button
                          className={secondary}
                          onClick={() => {
                            setError("");
                            setEditor({ kind: "role", member: m });
                          }}
                        >
                          Edit role
                        </button>
                        <button
                          className={secondary}
                          onClick={() =>
                            m.status === "active"
                              ? confirm(
                                  "Suspend access?",
                                  m.email,
                                  { action: "suspend", id: m.id },
                                  "Suspend access",
                                )
                              : confirm(
                                  "Restore access?",
                                  m.email,
                                  { action: "restore", id: m.id },
                                  "Restore access",
                                )
                          }
                        >
                          {m.status === "active" ? "Suspend" : "Restore"}
                        </button>
                      </>
                    )}
                    {can("team.remove") && (
                      <button
                        className={secondary}
                        onClick={() =>
                          confirm(
                            "Remove this member?",
                            m.email,
                            { action: "remove", id: m.id },
                            "Remove member",
                          )
                        }
                      >
                        Remove
                      </button>
                    )}
                  </div>
                )}
              </li>
            );
          })}
        </ul>
      </section>
      <section className="rounded-xl border">
        <h2 className="border-b px-4 py-3 font-semibold">Invitations</h2>
        {!invitations.length && (
          <p className="p-4 text-sm text-neutral-600">
            No outstanding invitations.
          </p>
        )}
        <ul className="divide-y">
          {invitations.map((i) => (
            <li
              key={i.id}
              className="flex flex-wrap items-center justify-between gap-3 p-4"
            >
              <div>
                <p className="break-all font-medium">{i.email}</p>
                <p className="text-sm text-neutral-600">
                  {grantName(i.grant)} ·{" "}
                  {Date.parse(i.expires) > now
                    ? "Pending · Expires"
                    : "Expired"}{" "}
                  {date(i.expires)}
                </p>
              </div>
              {can("team.invite") && covers(i.grant) && (
                <div className="flex gap-2">
                  <button
                    className={secondary}
                    disabled={pending}
                    onClick={() => void change({ action: "resend", id: i.id })}
                  >
                    Resend
                  </button>
                  <button
                    className={secondary}
                    disabled={pending}
                    onClick={() =>
                      confirm(
                        "Cancel invitation?",
                        i.email,
                        { action: "cancel", id: i.id },
                        "Cancel invitation",
                      )
                    }
                  >
                    Cancel
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      </section>
      <Dialog.Root
        open={open}
        onOpenChange={(v) => {
          if (!v && !lock.current) close();
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-[80] bg-black/40" />
          <Dialog.Content className="fixed left-1/2 top-1/2 z-[81] max-h-[85dvh] w-[calc(100%-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2 overflow-auto rounded-2xl bg-white p-5 shadow-xl">
            <div className="flex items-center justify-between gap-3">
              <Dialog.Title className="text-xl font-semibold">
                {confirmation?.title ||
                  (editor?.kind === "invite" ? "Invite member" : "Edit role")}
              </Dialog.Title>
              <Dialog.Close
                disabled={pending}
                aria-label="Close"
                className={secondary}
              >
                <X size={16} />
              </Dialog.Close>
            </div>
            <Dialog.Description className="mt-1 break-all text-sm text-neutral-600">
              {confirmation?.detail ||
                (editor?.kind === "role"
                  ? editor.member.email
                  : "Choose the access this person needs.")}
            </Dialog.Description>
            {error && (
              <p role="alert" className="mt-3 text-sm text-red-700">
                {error}
              </p>
            )}
            {editor && (
              <GrantForm
                editor={editor}
                team={team}
                pending={pending}
                submit={(body) => void change(body)}
              />
            )}
            {confirmation && (
              <div className="mt-5 flex gap-2">
                <Dialog.Close disabled={pending} className={secondary}>
                  Go back
                </Dialog.Close>
                <button
                  disabled={pending}
                  className={primary}
                  onClick={() => void change(confirmation.action)}
                >
                  {pending ? "Saving…" : confirmation.label}
                </button>
              </div>
            )}
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </section>
  );
}
