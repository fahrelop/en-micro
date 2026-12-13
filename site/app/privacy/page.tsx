import { Card } from "@/components/ui";

export const metadata = { title: "Privacy policy" };
const contact = process.env.NEXT_PUBLIC_ABUSE_EMAIL ?? "abuse@en-micro.online";

export default function Privacy() {
  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8 text-sm leading-relaxed text-ink-700 dark:text-ink-200">
      <header>
        <h1 className="text-2xl font-semibold text-ink-900 dark:text-ink-50">Privacy policy</h1>
        <p className="mt-1 text-ink-500">Last updated 13 December 2026</p>
      </header>
      <Card title="Your account">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>Your email address.</li>
          <li>If you sign in with Google or GitHub: the account ID that service gives us and the verified email it confirms. We ask Google only for your email, and GitHub only for your public profile ID and email addresses. We never receive your Google or GitHub password.</li>
          <li>If you sign up with a password: a one-way hash of it (bcrypt), never the password itself.</li>
          <li>Sign-in sessions and API keys, stored only as hashes.</li>
          <li>How many searches and results you used each day, to enforce plan limits. We delete these counts after 90 days.</li>
        </ul>
      </Card>
      <Card title="Visiting the site">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>Your IP address is used in memory to apply rate limits, and our web server logs requests (IP address, page, time) for security for up to 90 days.</li>
          <li>Cookies: <span className="font-mono">lens_session</span> keeps you signed in (30 days); <span className="font-mono">lens_oauth</span> exists for up to 10 minutes while you sign in with Google or GitHub. Your light or dark theme choice stays in your browser.</li>
          <li>No advertising, no analytics trackers, no third-party scripts.</li>
        </ul>
      </Card>
      <Card title="The data you can search">
        <p>The index describes websites, not people: which software a public homepage runs, its IP address, a few HTTP headers and its certificate. We never store page content. Site owners can opt out on the <a href="/scanner" className="underline">scanner page</a>.</p>
      </Card>
      <Card title="Sharing and deletion">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>We do not sell personal data. It is stored with our hosting providers, and passed to Google or GitHub only when you choose to sign in with them.</li>
          <li>To see or delete your account data, email <a href={`mailto:${contact}`} className="font-mono underline">{contact}</a> from the address on your account.</li>
          <li>If this policy changes, we update the date above.</li>
        </ul>
      </Card>
    </main>
  );
}
