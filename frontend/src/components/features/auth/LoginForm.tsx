"use client";

import { useCallback, useEffect, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { qk } from "@/lib/query/keys";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { loginSchema, LoginFormValues } from "@/lib/validations/auth";
import { apiFetch } from "@/lib/api/http";
import { authApi, type AuthUser } from "@/lib/api/auth";
import { applyFieldErrors, getErrorMessage } from "@/lib/api/form-errors";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form";
import { AuthShell } from "@/components/features/auth/AuthShell";
import {
  AuthField,
  OrDivider,
  SocialButtons,
  authPrimaryBtn,
} from "@/components/features/auth/AuthControls";
import Link from "next/link";
import { teamHome } from "@/lib/api/team";
import { useRouter, useSearchParams } from "next/navigation";
import { Loader2, Lock, Mail } from "lucide-react";

const textLink =
  "rounded-sm font-semibold text-[#0C68F6] underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-[#0C68F6] focus-visible:ring-offset-2";

const socialErrors: Record<string, string> = {
  social_cancelled: "Sign-in was cancelled. You can try again.",
  social_expired: "That sign-in took too long. Please try again.",
  social_failed: "We couldn't sign you in with that account. Please try again.",
  social_unavailable: "That sign-in method isn't available right now.",
  social_email_unverified:
    "Your account has no verified email address, so we can't use it to sign in.",
  social_email_taken: "An account with this email already exists.",
  social_suspended:
    "This account has been suspended. Contact support if you believe this is a mistake.",
  social_not_allowed: "This account can't sign in with Google or Apple.",
};

export function LoginForm() {
  const router = useRouter();
  const qc = useQueryClient();
  const searchParams = useSearchParams();
  const next = searchParams.get("next");

  const form = useForm<LoginFormValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: "", password: "" },
  });

  // A failed Google / Apple sign-in sends people back here with ?error=social_...
  const socialError = searchParams.get("error");
  const [serverError, setServerError] = useState<string | null>(
    socialError ? (socialErrors[socialError] ?? null) : null,
  );

  const linking = socialError === "social_link_required";
  const [pending, setPending] = useState<{
    email: string;
    provider: string;
  } | null>(null);
  useEffect(() => {
    if (!linking) return;
    const controller = new AbortController();
    apiFetch<{ email: string; provider: string }>("/auth/social/pending", {
      signal: controller.signal,
      skipRefresh: true,
    })
      .then((link) => {
        setPending(link);
        form.setValue("email", link.email);
      })
      .catch(() => {
        if (!controller.signal.aborted)
          setServerError(
            "Connection expired. Start Google or Apple sign-in again.",
          );
      });
    return () => controller.abort();
  }, [linking, form]);

  const [verify, setVerify] = useState(searchParams.get("step") === "verify");
  const [code, setCode] = useState("");
  const [recover, setRecover] = useState(false);
  const [methods, setMethods] = useState<{
    email: boolean;
    authenticator: boolean;
  }>();
  const [useEmail, setUseEmail] = useState(false);
  const [sending, setSending] = useState(false);
  const [sent, setSent] = useState(false);
  const sendLoginCode = useCallback(async () => {
    setUseEmail(true);
    setSending(true);
    setServerError(null);
    try {
      await apiFetch("/auth/two-step/login", {
        method: "POST",
        body: { action: "send-email" },
        skipRefresh: true,
      });
      setSent(true);
    } catch (error) {
      setServerError(
        getErrorMessage(error, "Could not send the sign-in code."),
      );
    } finally {
      setSending(false);
    }
  }, []);
  useEffect(() => {
    if (!verify) return;
    const controller = new AbortController();
    apiFetch<{ email: boolean; authenticator: boolean }>(
      "/auth/two-step/login",
      {
        signal: controller.signal,
        skipRefresh: true,
      },
    )
      .then((result) => {
        if (controller.signal.aborted) return;
        setMethods(result);
        if (result.email && !result.authenticator) void sendLoginCode();
      })
      .catch((error) => {
        if (!controller.signal.aborted)
          setServerError(getErrorMessage(error, "Start sign-in again."));
      });
    return () => controller.abort();
  }, [verify, sendLoginCode]);
  const mutation = useMutation({
    mutationFn: (values: LoginFormValues) =>
      verify
        ? apiFetch<{ user: AuthUser }>("/auth/two-step/login", {
            method: "POST",
            body: { code, recover, useEmail },
            skipRefresh: true,
          }).then((result) => result.user)
        : linking
          ? authApi.linkProvider(values.password)
          : authApi.login(values),
    onMutate: () => setServerError(null),
    onSuccess: (user) => {
      if ("twoStepRequired" in user) {
        setVerify(true);
        form.reset();
        return;
      }
      // A new login is a new identity: drop everything cached for the previous
      // one, otherwise an old "who am I" (e.g. a buyer) is reused for up to 5
      // minutes and a seller gets bounced to /account.
      qc.clear();
      qc.setQueryData(qk.auth.me, user);

      // Role-based landing:
      //   admin                  → /admin (asks for the admin 2FA if needed)
      //   seller with a store   → /seller/<slug>/dashboard
      //   seller without a store → /seller/setup
      //   buyer                  → /account
      const roleDest =
        user.role === "ADMIN"
          ? "/admin"
          : user.role === "SELLER"
            ? user.storeSlug
              ? `/seller/${user.storeSlug}/dashboard`
              : "/seller/setup"
            : "/account";

      // Honor ?next= if the visitor was bounced from a protected page.
      const dest =
        next && /^\/(?![\/\\])/.test(next) && !/[\u0000-\u0020\\]/.test(next)
          ? next
          : roleDest;
      // A seller-role account without a store of its own may be a team
      // member: send them to the store they belong to, not to store setup.
      if (dest === "/seller/setup" && user.role === "SELLER") {
        void teamHome().then((home) => {
          router.push(home ?? dest);
          router.refresh();
        });
        return;
      }
      router.push(dest);
      router.refresh();
    },
    onError: (error) => {
      if (applyFieldErrors(form, error)) return;
      setServerError(
        getErrorMessage(
          error,
          "We couldn't sign you in. Please check your details and try again.",
          {
            INVALID_CREDENTIALS:
              "We couldn't sign you in. Please check your details and try again.",
            ACCOUNT_SUSPENDED:
              "This account has been suspended. Contact support if you believe this is a mistake.",
            RATE_LIMITED:
              "Too many attempts. Please wait a moment and try again.",
            NETWORK_ERROR:
              "Couldn't reach the server. Check your connection and try again.",
          },
        ),
      );
    },
  });

  if (verify)
    return (
      <AuthShell>
        <h1 className="text-xl font-semibold">Two-step verification</h1>
        <form
          className="mt-4 space-y-4"
          onSubmit={(event) => {
            event.preventDefault();
            if (!mutation.isPending) mutation.mutate(form.getValues());
          }}
        >
          {!recover && methods?.email && (
            <div className="flex flex-wrap gap-2">
              <Button
                type="button"
                variant="outline"
                disabled={sending || mutation.isPending}
                onClick={sendLoginCode}
              >
                {sending
                  ? "Sending…"
                  : sent
                    ? "Resend email code"
                    : "Email me a code"}
              </Button>
              {useEmail && methods.authenticator && (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    setUseEmail(false);
                    setCode("");
                    setServerError(null);
                  }}
                >
                  Use authenticator app
                </Button>
              )}
            </div>
          )}
          {sent && useEmail && !recover && (
            <p role="status" className="text-sm">
              Check your email for a six-digit sign-in code. It expires in five
              minutes.
            </p>
          )}
          <label className="block text-sm">
            {recover
              ? "Single-use recovery code"
              : useEmail
                ? "Email or recovery code"
                : "Authenticator or recovery code"}
            <input
              className="mt-2 block w-full rounded-md border p-2"
              autoFocus
              autoComplete="one-time-code"
              required
              maxLength={24}
              value={code}
              onChange={(event) => setCode(event.target.value.trim())}
            />
          </label>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              checked={recover}
              onChange={(e) => setRecover(e.target.checked)}
            />
            I lost access to my verification method. Use a recovery code to turn
            off two-step verification so I can set it up again.
          </label>
          {serverError && (
            <p role="alert" className="text-sm text-destructive">
              {serverError}
            </p>
          )}
          <Button disabled={mutation.isPending} type="submit">
            {recover ? "Recover account" : "Verify and sign in"}
          </Button>
          <a className="block text-sm underline" href="/login">
            Start sign-in again
          </a>
        </form>
      </AuthShell>
    );

  return (
    <AuthShell>
      <h1 className="text-3xl font-semibold tracking-tight text-foreground">
        Sign in to <span className="text-[#0C68F6]">SnappyShops</span>
      </h1>

      {linking && pending && (
        <p className="mt-4 text-sm">
          Enter the SnappyShop password for <strong>{pending.email}</strong> to
          connect {pending.provider === "google" ? "Google" : "Apple"}.
        </p>
      )}
      <Form {...form}>
        <form
          onSubmit={form.handleSubmit((data) => mutation.mutate(data))}
          className="mt-8 space-y-3"
          noValidate
        >
          {!linking && (
            <AuthField
              control={form.control}
              name="email"
              placeholder="Email"
              type="email"
              icon={Mail}
              autoComplete="email"
            />
          )}
          <AuthField
            control={form.control}
            name="password"
            placeholder="Password"
            type="password"
            icon={Lock}
            autoComplete="current-password"
          />

          <div className="pb-1 text-center">
            <Link
              href="/forgot-password"
              className={`${textLink} text-sm font-medium`}
            >
              Forgot password?
            </Link>
          </div>

          {serverError && (
            <p
              role="alert"
              className="auth-swap rounded-xl border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive"
            >
              {serverError}
            </p>
          )}

          <Button
            type="submit"
            className={authPrimaryBtn}
            disabled={mutation.isPending || (linking && !pending)}
          >
            {mutation.isPending ? (
              <>
                <Loader2 className="h-4 w-4 animate-spin" /> Signing in...
              </>
            ) : linking ? (
              "Connect and sign in"
            ) : (
              "Login"
            )}
          </Button>
        </form>
      </Form>

      <div className="my-6">
        <OrDivider />
      </div>

      <SocialButtons next={next} />

      <p className="mt-6 text-center text-sm text-muted-foreground">
        Need an account?{" "}
        <Link href="/register" className={textLink}>
          Sign up
        </Link>
      </p>
      <p className="mt-2 text-center text-sm text-muted-foreground">
        Want to sell?{" "}
        <Link href="/register?role=seller" className={textLink}>
          Open a store
        </Link>
      </p>
    </AuthShell>
  );
}
