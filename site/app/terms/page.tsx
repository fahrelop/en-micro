import { Card } from "@/components/ui";

export const metadata = { title: "Terms of use" };
const contact = process.env.NEXT_PUBLIC_ABUSE_EMAIL ?? "abuse@en-micro.online";

export default function Terms() {
  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8 text-sm leading-relaxed text-ink-700 dark:text-ink-200">
      <header>
        <h1 className="text-2xl font-semibold text-ink-900 dark:text-ink-50">Terms of use</h1>
        <p className="mt-1 text-ink-500">Last updated 13 December 2026</p>
      </header>
      <Card title="Using en-micro lens">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>Use the service for lawful purposes: security research, defending systems, bug bounty programs, and market or academic research.</li>
          <li>Do not use results to access, test or attack systems you are not authorized to, and follow the laws that apply to you.</li>
          <li>Do not get around the limits of your plan, for example with several accounts or by sharing an API key.</li>
          <li>Do not resell or republish the data in bulk without our written agreement.</li>
        </ul>
      </Card>
      <Card title="Accounts and API keys">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>Keep your API key secret. Replace it on the account page if it leaks; the old key stops working at once.</li>
          <li>We may limit or disable accounts that break these terms or put the service at risk.</li>
        </ul>
      </Card>
      <Card title="The data">
        <ul className="list-disc space-y-1.5 pl-5">
          <li>Results come from automated scans of public homepages and can be outdated or wrong. Detections marked <em>probable</em> rest on weaker evidence.</li>
          <li>The service is provided as is, without warranties, and we are not liable for decisions made from its data.</li>
        </ul>
      </Card>
      <Card title="Changes and contact">
        <p>We may change these terms and the plans; the date above shows the latest version. Questions: <a href={`mailto:${contact}`} className="font-mono underline">{contact}</a>.</p>
      </Card>
    </main>
  );
}
