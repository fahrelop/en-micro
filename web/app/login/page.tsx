"use client";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { login } from "@/lib/api/endpoints";
import { ApiError } from "@/lib/api/client";
import { Button, ErrorNote, Field, Input } from "@/components/ui";
import { Logo } from "@/components/shell";

function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const qc = useQueryClient();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  const next = params.get("next");
  const target = next && next.startsWith("/") && !next.startsWith("//") ? next : "/";

  return (
    <form
      className="space-y-4"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        setError(null);
        try {
          const me = await login(username, password);
          qc.setQueryData(["me"], me);
          router.replace(target);
        } catch (err) {
          // docs/api.md: 5 failed logins/min per IP and per username -> 429 with Retry-After.
          if (err instanceof ApiError && err.status === 429) {
            setError(new Error(`Too many attempts. Wait ${err.retryAfter ?? 60} s and try again.`));
          } else {
            setError(err);
          }
          setBusy(false);
        }
      }}
    >
      <Field label="Username">{(id) => <Input id={id} autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} required autoFocus />}</Field>
      <Field label="Password">
        {(id) => <Input id={id} type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />}
      </Field>
      <ErrorNote error={error} />
      <Button type="submit" variant="primary" className="w-full" busy={busy}>
        Sign in
      </Button>
    </form>
  );
}

export default function LoginPage() {
  return (
    <main className="flex min-h-screen items-center justify-center px-4">
      <div className="w-full max-w-sm">
        <div className="mb-6 flex justify-center">
          <Logo />
        </div>
        <div className="rounded-lg border border-slate-200 bg-white p-6 shadow-sm">
          <h1 className="mb-1 text-lg font-semibold">Sign in</h1>
          <p className="mb-5 text-sm text-slate-500">Operator console</p>
          <Suspense>
            <LoginForm />
          </Suspense>
        </div>
        {process.env.NEXT_PUBLIC_EM_MOCK === "1" && (
          <p className="mt-4 text-center text-xs text-slate-500">
            Mock API: sign in with <code className="font-mono">admin</code> / <code className="font-mono">admin</code>
          </p>
        )}
      </div>
    </main>
  );
}
