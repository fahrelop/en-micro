"use client";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Card, ErrorNote, Field, Input } from "./ui";
import { ProviderButtons, SIGNIN_ERRORS } from "./provider-buttons";
import { login, signup } from "@/lib/api/endpoints";
import { keys } from "@/lib/api/hooks";

export function AuthForm({ mode }: { mode: "login" | "signup" }) {
  const router = useRouter();
  const params = useSearchParams();
  const qc = useQueryClient();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const signinError = params.get("error");
  const m = useMutation({
    mutationFn: () => (mode === "login" ? login(email, password) : signup(email, password)),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: keys.me });
      qc.removeQueries({ queryKey: ["search"] });
      const next = params.get("next");
      router.push(next && next.startsWith("/") && !next.startsWith("//") ? next : "/account");
    },
  });
  return (
    <main className="mx-auto max-w-sm px-4 py-16">
      <h1 className="mb-1 text-2xl font-semibold">{mode === "login" ? "Log in" : "Create a free account"}</h1>
      <p className="mb-6 text-sm text-ink-600 dark:text-ink-300">
        {mode === "login" ? "Welcome back." : "100 results per page, 1,000 results a day, and an API key."}
        {mode === "signup" && (
          <>
            {" "}By signing up you agree to the <Link href="/terms" className="underline">terms</Link> and <Link href="/privacy" className="underline">privacy policy</Link>.
          </>
        )}
      </p>
      {signinError && (
        <div className="mb-4">
          <ErrorNote error={new Error(SIGNIN_ERRORS[signinError] ?? SIGNIN_ERRORS.server)} />
        </div>
      )}
      <Card>
        <ProviderButtons next={params.get("next")} />
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            m.mutate();
          }}
        >
          <Field label="Email">{(id) => <Input id={id} type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} />}</Field>
          <Field label="Password" hint={mode === "signup" ? "At least 10 characters." : undefined}>
            {(id) => (
              <Input id={id} type="password" autoComplete={mode === "login" ? "current-password" : "new-password"} required minLength={mode === "signup" ? 10 : undefined} value={password} onChange={(e) => setPassword(e.target.value)} />
            )}
          </Field>
          <ErrorNote error={m.error} />
          <Button type="submit" variant="primary" busy={m.isPending} className="w-full">
            {mode === "login" ? "Log in" : "Sign up"}
          </Button>
        </form>
      </Card>
      <p className="mt-4 text-center text-sm text-ink-500">
        {mode === "login" ? (
          <>No account? <Link href="/signup" className="text-beam-700 underline dark:text-beam-300">Sign up free</Link></>
        ) : (
          <>Already registered? <Link href="/login" className="text-beam-700 underline dark:text-beam-300">Log in</Link></>
        )}
      </p>
    </main>
  );
}
