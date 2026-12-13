"use client";
import { providerStartURL } from "@/lib/api/endpoints";
import { useProviders } from "@/lib/api/hooks";

const LABEL: Record<string, string> = { google: "Google", github: "GitHub" };

function Icon({ provider }: { provider: string }) {
  if (provider === "google")
    return (
      <svg viewBox="0 0 24 24" className="h-5 w-5" aria-hidden>
        <path fill="#4285F4" d="M23.5 12.3c0-.8-.1-1.6-.2-2.3H12v4.5h6.5a5.6 5.6 0 0 1-2.4 3.6v3h3.9c2.2-2.1 3.5-5.1 3.5-8.8z" />
        <path fill="#34A853" d="M12 24c3.2 0 6-1.1 8-2.9l-3.9-3c-1.1.7-2.5 1.2-4.1 1.2-3.1 0-5.8-2.1-6.7-5H1.3v3.1A12 12 0 0 0 12 24z" />
        <path fill="#FBBC05" d="M5.3 14.3a7.2 7.2 0 0 1 0-4.6V6.6H1.3a12 12 0 0 0 0 10.8l4-3.1z" />
        <path fill="#EA4335" d="M12 4.8c1.8 0 3.3.6 4.6 1.8l3.4-3.4A12 12 0 0 0 1.3 6.6l4 3.1c.9-2.9 3.6-4.9 6.7-4.9z" />
      </svg>
    );
  return (
    <svg viewBox="0 0 24 24" className="h-5 w-5" fill="currentColor" aria-hidden>
      <path d="M12 .5a12 12 0 0 0-3.8 23.4c.6.1.8-.3.8-.6v-2c-3.3.7-4-1.6-4-1.6-.6-1.4-1.4-1.8-1.4-1.8-1.1-.7.1-.7.1-.7 1.2.1 1.8 1.2 1.8 1.2 1.1 1.8 2.9 1.3 3.6 1 .1-.8.4-1.3.8-1.6-2.7-.3-5.5-1.3-5.5-6 0-1.3.5-2.4 1.2-3.2-.1-.3-.5-1.5.1-3.2 0 0 1-.3 3.3 1.2a11.5 11.5 0 0 1 6 0C17.3 4.6 18.3 5 18.3 5c.7 1.7.3 2.9.1 3.2.8.8 1.2 1.9 1.2 3.2 0 4.6-2.8 5.6-5.5 5.9.4.4.8 1.1.8 2.2v3.3c0 .3.2.7.8.6A12 12 0 0 0 12 .5z" />
    </svg>
  );
}

/** "Continue with Google / GitHub", only for providers the server has configured. */
export function ProviderButtons({ next }: { next?: string | null }) {
  const p = useProviders();
  const list = p.data?.providers ?? [];
  if (list.length === 0) return null;
  return (
    <div className="space-y-2">
      {list.map((name) => (
        <a
          key={name}
          href={providerStartURL(name, next)}
          className="flex w-full items-center justify-center gap-3 rounded-lg border border-ink-200 bg-white px-3.5 py-2.5 text-sm font-medium text-ink-800 hover:bg-ink-50 dark:border-ink-700 dark:bg-ink-900 dark:text-ink-100 dark:hover:bg-ink-800"
        >
          <Icon provider={name} />
          Continue with {LABEL[name] ?? name}
        </a>
      ))}
      <div className="flex items-center gap-3 py-2 text-xs text-ink-500">
        <span className="h-px flex-1 bg-ink-200 dark:bg-ink-800" />
        or with email
        <span className="h-px flex-1 bg-ink-200 dark:bg-ink-800" />
      </div>
    </div>
  );
}

/** Messages for the ?error= codes the sign-in callback sends back. */
export const SIGNIN_ERRORS: Record<string, string> = {
  cancelled: "Sign-in was cancelled.",
  state: "That sign-in link expired or was opened in another browser. Please try again.",
  provider: "We could not confirm your sign-in with the provider. Please try again.",
  email: "Your account has no verified email address. Verify one with the provider, then try again.",
  disabled: "This account is disabled. Contact us via the scanner page.",
  limit: "Too many new accounts from your network. Try again in an hour.",
  server: "Something went wrong on our side. Please try again.",
};
