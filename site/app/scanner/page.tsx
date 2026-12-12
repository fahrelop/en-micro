import { Card } from "@/components/ui";

export const metadata = { title: "Our scanner and opt-out" };

const abuse = process.env.NEXT_PUBLIC_ABUSE_EMAIL ?? "abuse@en-micro.online";

export default function Scanner() {
  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8">
      <header>
        <h1 className="text-2xl font-semibold">Our scanner</h1>
        <p className="mt-1 text-ink-600 dark:text-ink-300">
          If you found <span className="font-mono">en-micro</span> in your logs: that was us. en-micro lens indexes which software public websites run, so people can find, for example, every site still on an outdated CMS.
        </p>
      </header>
      <Card title="What it does">
        <ul className="list-disc space-y-1.5 pl-5 text-sm text-ink-700 dark:text-ink-200">
          <li>One request for the homepage of a domain: HTTPS first, plain HTTP if that fails, following at most 3 redirects.</li>
          <li>It reads at most the first 64 KB of the page and stops as soon as it has identified the software.</li>
          <li>It never logs in, submits forms, guesses passwords, follows other links or sends exploits.</li>
          <li>At most 4 requests at a time to one IP address, so shared hosting is not overloaded.</li>
          <li>It only connects to public IP addresses and identifies itself with a User-Agent that links to this page.</li>
        </ul>
      </Card>
      <Card title="What we keep">
        <ul className="list-disc space-y-1.5 pl-5 text-sm text-ink-700 dark:text-ink-200">
          <li>The IP address, HTTP status and the Server, X-Powered-By and Content-Type headers.</li>
          <li>Facts about the TLS certificate: issuer, subject, expiry and whether it passed basic checks.</li>
          <li>Which CMS the page uses, its version when the page states it, and WordPress plugin and theme names.</li>
          <li>We never store page content.</li>
        </ul>
      </Card>
      <Card title="Opt out">
        <p className="text-sm text-ink-700 dark:text-ink-200">
          Email <a href={`mailto:${abuse}?subject=Opt-out`} className="font-mono text-beam-700 underline dark:text-beam-300">{abuse}</a> with the domain(s) you want excluded, from an address at that domain or with another way to show it is yours. We answer within 24 hours. Once added, the domain and its subdomains disappear from search at once and are never requested again.
        </p>
        <p className="mt-3 text-sm text-ink-700 dark:text-ink-200">Use the same address to report a problem with our scanner or to ask about your account.</p>
      </Card>
    </main>
  );
}
