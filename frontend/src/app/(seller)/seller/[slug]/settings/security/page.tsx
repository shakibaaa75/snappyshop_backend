"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { TwoStepSettings } from "@/components/seller/settings/TwoStepSettings";
import { authApi } from "@/lib/api/auth";
import { apiFetch } from "@/lib/api/http";
import { getApiErrorMessage } from "@/lib/api/form-errors";
import {
  SettingsCard,
  SettingsPageHeader,
} from "@/components/seller/settings/settings-ui";
import { PasswordStrength } from "@/components/features/auth/PasswordStrength";
import { PasswordInput } from "@/components/ui/password-input";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";

export default function SecurityPage() {
  const [account, setAccount] = useState<{
    hasPassword: boolean;
    changed?: string | null;
  }>();
  const [password, setPassword] = useState("");
  const [success, setSuccess] = useState<"created" | "changed" | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const currentPassword = useRef<HTMLInputElement>(null);
  const reopening = useRef(false);
  useEffect(() => {
    if (success) heading.current?.focus();
    else if (reopening.current) {
      currentPassword.current?.focus();
      reopening.current = false;
    }
  }, [success]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  useEffect(() => {
    let mounted = true;
    authApi
      .me()
      .then((user) => {
        if (mounted)
          setAccount({
            hasPassword: !!user.signInMethods?.includes("email"),
            changed: user.passwordChangedAt,
          });
      })
      .catch((err) => {
        if (mounted)
          setError(
            getApiErrorMessage(err, "Could not load security settings."),
          );
      });
    return () => {
      mounted = false;
    };
  }, []);

  async function sendCode() {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await apiFetch("/auth/password/set/request", { method: "POST" });
      setNotice(
        "Check your account email for a six-digit code. It expires in five minutes.",
      );
    } catch (err) {
      setError(getApiErrorMessage(err, "Could not send the code."));
    } finally {
      setBusy(false);
    }
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!account || busy) return;
    const form = event.currentTarget;
    const values = new FormData(form);
    setError("");
    setNotice("");
    if (password !== values.get("confirmPassword")) {
      setError("Passwords do not match.");
      return;
    }
    setBusy(true);
    try {
      const result = await apiFetch<{ passwordChangedAt: string }>(
        account.hasPassword ? "/auth/password/change" : "/auth/password/create",
        { method: "POST", body: Object.fromEntries(values) },
      );
      setAccount({ hasPassword: true, changed: result.passwordChangedAt });
      form.reset();
      setPassword("");
      setSuccess(account.hasPassword ? "changed" : "created");
    } catch (err) {
      setError(getApiErrorMessage(err, "Could not save your password."));
    } finally {
      setBusy(false);
    }
  }

  if (success) {
    return (
      <>
        <SettingsPageHeader title="Security" />
        <SettingsCard className="max-w-xl">
          <div className="flex flex-col items-center px-2 py-7 text-center">
            <span
              className="password-success-icon mb-5 grid h-14 w-14 place-items-center rounded-full bg-[#0C68F6]/10 text-[#0C68F6]"
              aria-hidden="true"
            >
              <svg width="30" height="30" viewBox="0 0 24 24" fill="none">
                <path
                  className="password-success-check"
                  d="m5 12 4.5 4.5L19 7"
                  pathLength="1"
                  stroke="currentColor"
                  strokeWidth="2.4"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                />
              </svg>
            </span>
            <h3
              ref={heading}
              tabIndex={-1}
              className="text-xl font-semibold tracking-tight"
            >
              {success === "created"
                ? "Password created successfully"
                : "Password changed successfully"}
            </h3>
            <p className="mt-2 max-w-sm text-sm text-muted-foreground">
              You’re still signed in here. Your other sessions have been signed
              out.
            </p>
            <Button
              type="button"
              variant="outline"
              className="mt-6"
              onClick={() => {
                reopening.current = true;
                setSuccess(null);
              }}
            >
              {success === "created"
                ? "Change password"
                : "Change password again"}
            </Button>
          </div>
          <style>{`
          @media (prefers-reduced-motion: no-preference) {
            .password-success-icon { animation: password-success-enter 280ms ease-out both; }
            .password-success-check { stroke-dasharray: 1; animation: password-success-draw 320ms ease-out 140ms both; }
          }
          @keyframes password-success-enter {
            from { opacity: 0; transform: scale(.85); }
            to { opacity: 1; transform: scale(1); }
          }
          @keyframes password-success-draw {
            from { stroke-dashoffset: 1; }
            to { stroke-dashoffset: 0; }
          }
        `}</style>
        </SettingsCard>
      </>
    );
  }

  return (
    <>
      <SettingsPageHeader title="Security" />
      <SettingsCard className="max-w-xl">
        <h3 className="text-lg font-semibold">
          {account?.hasPassword === false ? "Create a password" : "Password"}
        </h3>
        {error && (
          <p role="alert" className="mt-3 text-sm text-destructive">
            {error}
          </p>
        )}
        {notice && (
          <p role="status" className="mt-3 text-sm">
            {notice}
          </p>
        )}
        {!account && !error && <p role="status">Loading…</p>}
        {account && (
          <form onSubmit={save} className="mt-4 space-y-4">
            <p className="text-sm text-muted-foreground">
              {account.hasPassword
                ? `Last password change · ${account.changed ? new Date(account.changed).toLocaleString() : "Date unavailable"}`
                : "Add email and password sign-in to your existing account."}
            </p>
            {account.hasPassword ? (
              <div>
                <label htmlFor="current">Current password</label>
                <PasswordInput
                  ref={currentPassword}
                  id="current"
                  name="currentPassword"
                  autoComplete="current-password"
                  required
                />
              </div>
            ) : (
              <div className="space-y-2">
                <Button
                  type="button"
                  variant="outline"
                  disabled={busy}
                  onClick={sendCode}
                >
                  Email verification code
                </Button>
                <div>
                  <label htmlFor="code">Verification code</label>
                  <Input
                    id="code"
                    name="code"
                    autoComplete="one-time-code"
                    inputMode="numeric"
                    pattern="[0-9]{6}"
                    maxLength={6}
                    required
                  />
                </div>
              </div>
            )}
            <div>
              <label htmlFor="next">New password</label>
              <PasswordInput
                id="next"
                name="newPassword"
                autoComplete="new-password"
                minLength={8}
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
              <PasswordStrength password={password} />
            </div>
            <div>
              <label htmlFor="confirm">Confirm new password</label>
              <PasswordInput
                id="confirm"
                name="confirmPassword"
                autoComplete="new-password"
                required
              />
            </div>
            <p className="text-sm text-muted-foreground">
              Use at least 8 characters. Saving signs out your other sessions.
            </p>
            <Button type="submit" disabled={busy}>
              {account.hasPassword ? "Change password" : "Create password"}
            </Button>
          </form>
        )}
      </SettingsCard>
      {account && <TwoStepSettings hasPassword={account.hasPassword} />}
    </>
  );
}
