"use client";

import { useEffect, useState, type FormEvent } from "react";
import { apiFetch } from "@/lib/api/http";
import { getApiErrorMessage } from "@/lib/api/form-errors";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { SettingsCard } from "./settings-ui";

type Factor = {
  enabled: boolean;
  email: boolean;
  authenticator: boolean;
  remaining: number;
  ticket?: string;
  qr?: string;
  key?: string;
  codes?: string[];
};
type Action = "enroll" | "enroll-email" | "confirm" | "disable" | "regenerate";
const path = "/auth/two-step";

export function TwoStepSettings({ hasPassword }: { hasPassword: boolean }) {
  const [state, setState] = useState<Factor>();
  const [action, setAction] = useState<Action>();
  const [useEmail, setUseEmail] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    apiFetch<Factor>(path, { signal: controller.signal })
      .then(setState)
      .catch((err) => {
        if (!controller.signal.aborted)
          setError(
            getApiErrorMessage(err, "Could not load two-step verification."),
          );
      });
    return () => controller.abort();
  }, []);

  function close() {
    setAction(undefined);
    setUseEmail(false);
    setError("");
    setNotice("");
    setState(
      (value) =>
        value && {
          enabled: value.enabled,
          remaining: value.remaining,
          email: value.email,
          authenticator: value.authenticator,
        },
    );
  }

  async function sendEmail(factor = false) {
    setBusy(true);
    setError("");
    try {
      await apiFetch(path, {
        method: "POST",
        body: { action: factor ? "send-factor-email" : "email" },
      });
      if (factor) setUseEmail(true);
      setNotice(
        factor
          ? "Check your verification email for a security change code."
          : "Check your account email for a reauthentication code.",
      );
    } catch (err) {
      setError(getApiErrorMessage(err, "Could not send the email."));
    } finally {
      setBusy(false);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || !action) return;
    const form = event.currentTarget;
    const body = {
      ...Object.fromEntries(new FormData(form)),
      action,
      useEmail: useEmail || !state?.authenticator,
      ticket: state?.ticket,
    };
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const next = await apiFetch<Factor>(path, {
        method: "POST",
        body,
        skipRefresh: true,
      });
      form.reset();
      setState(next);
      setUseEmail(false);
      setAction(next.ticket ? "confirm" : undefined);
    } catch (err) {
      setError(getApiErrorMessage(err, "Verification failed. Try again."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <SettingsCard className="mt-5 max-w-xl">
      <h3 className="text-lg font-semibold">Two-step verification</h3>
      {error && (
        <p role="alert" className="my-2 text-sm text-destructive">
          {error}
        </p>
      )}
      {notice && (
        <p role="status" className="my-2 text-sm">
          {notice}
        </p>
      )}
      {state ? (
        <>
          <p className="mt-2 text-sm">
            {state.enabled
              ? "Enabled · " +
                [
                  state.authenticator && "Authenticator app",
                  state.email && "Email verification",
                ]
                  .filter(Boolean)
                  .join(" and ")
              : "Disabled"}
          </p>
          {state.enabled && (
            <p className="mt-1 text-sm">
              Recovery codes remaining: {state.remaining}
            </p>
          )}
          {state.codes ? (
            <div className="mt-4 space-y-3">
              <h4 className="font-medium">Save your recovery codes</h4>
              <p className="text-sm">
                Keep these somewhere private. Each works once. This is the only
                time you can see them.
              </p>
              <ul className="grid gap-2 rounded-md bg-muted p-3 font-mono text-sm sm:grid-cols-2">
                {state.codes.map((code) => (
                  <li key={code}>{code}</li>
                ))}
              </ul>
              <Button onClick={close}>I’ve saved my codes</Button>
            </div>
          ) : action ? (
            <form key={action} onSubmit={submit} className="mt-4 space-y-4">
              {action === "confirm" ? (
                state.qr ? (
                  <>
                    <p className="text-sm">
                      Scan this QR code with Google Authenticator, Microsoft
                      Authenticator or Authy. You can also enter the setup key
                      manually.
                    </p>
                    {/* The backend generates the QR locally. The secret never goes to an image service. */}
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src={state.qr}
                      alt="Authenticator setup QR code"
                      width={224}
                      height={224}
                    />
                    <p className="break-all font-mono text-sm">{state.key}</p>
                  </>
                ) : (
                  <p className="text-sm">
                    Enter the six-digit setup code sent to your account email.
                  </p>
                )
              ) : hasPassword ? (
                <label className="block text-sm">
                  Current password
                  <Input
                    required
                    name="password"
                    type="password"
                    autoComplete="current-password"
                  />
                </label>
              ) : (
                <div className="space-y-2">
                  <Button
                    type="button"
                    variant="outline"
                    disabled={busy}
                    onClick={() => sendEmail()}
                  >
                    Email me a reauthentication code
                  </Button>
                  <label className="block text-sm">
                    Reauthentication code
                    <Input
                      required
                      name="emailCode"
                      inputMode="numeric"
                      pattern="[0-9]{6}"
                      autoComplete="one-time-code"
                    />
                  </label>
                </div>
              )}
              {action !== "confirm" && state.email && (
                <div className="flex flex-wrap gap-2">
                  <Button
                    type="button"
                    variant="outline"
                    disabled={busy}
                    onClick={() => sendEmail(true)}
                  >
                    Email me a security change code
                  </Button>
                  {useEmail && state.authenticator && (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => setUseEmail(false)}
                    >
                      Use authenticator app
                    </Button>
                  )}
                </div>
              )}
              {(action === "confirm" || state.enabled) && (
                <label className="block text-sm">
                  {action === "confirm"
                    ? state.qr
                      ? "Six-digit authenticator code"
                      : "Email setup code"
                    : useEmail || !state.authenticator
                      ? "Security change code or recovery code"
                      : "Authenticator or recovery code"}
                  <Input
                    required
                    name="code"
                    pattern={action === "confirm" ? "[0-9]{6}" : undefined}
                    maxLength={24}
                    autoComplete="one-time-code"
                  />
                </label>
              )}
              {action === "regenerate" && (
                <p className="text-sm">
                  Generating a new set invalidates all previous recovery codes.
                </p>
              )}
              <div className="flex flex-wrap gap-2">
                <Button disabled={busy} type="submit">
                  {
                    {
                      enroll: "Continue",
                      "enroll-email": "Send setup code",
                      confirm: "Verify and enable",
                      disable: "Confirm disable",
                      regenerate: "Generate new codes",
                    }[action]
                  }
                </Button>
                <Button
                  disabled={busy}
                  type="button"
                  variant="outline"
                  onClick={close}
                >
                  Cancel
                </Button>
              </div>
            </form>
          ) : (
            <div className="mt-4 flex flex-wrap gap-2">
              {!state.authenticator && (
                <Button onClick={() => setAction("enroll")}>
                  Set up authenticator
                </Button>
              )}
              {!state.email && (
                <Button
                  variant="outline"
                  onClick={() => setAction("enroll-email")}
                >
                  Set up email verification
                </Button>
              )}
              {state.enabled && (
                <>
                  <Button
                    variant="outline"
                    onClick={() => setAction("regenerate")}
                  >
                    Generate recovery codes
                  </Button>
                  <Button
                    variant="outline"
                    onClick={() => setAction("disable")}
                  >
                    Disable two-step verification
                  </Button>
                </>
              )}
            </div>
          )}
        </>
      ) : (
        !error && <p role="status">Loading…</p>
      )}
    </SettingsCard>
  );
}
