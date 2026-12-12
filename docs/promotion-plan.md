# en-micro Lens: how we will promote it (draft)

Draft, 2026-12-12. It builds on the market report in `reports/Internet asset search market.md` and the notes in
`research_notes/Internet asset search market/`. It doesn't repeat them: read the report for market size,
competitors and pricing. Figures marked **[assumption]** are planning inputs, not findings.

## The short version

Promote the **data before the product**. Today en-micro Lens has a working scanner, a WordPress inventory and an
admin console, but no public search page. The fastest credible way to get attention is therefore to publish what
the scanner finds (WordPress adoption and outdated-version exposure in Indonesia and Southeast Asia), collect a
waitlist with it, and open the search engine to that waitlist. After that, follow the sequence every successful
entrant used: a free or cheap wedge into the hacker community, distribution through the tools they already run,
then paid tiers for practitioner firms and technographics buyers.

Three things we have that incumbents don't, and that every message should come back to:

1. **Domain-first web data.** We fingerprint named websites, not just IPs, so we see what IP-first engines miss
   behind shared hosting and CDNs.
2. **A regional, non-PRC engine with transparent prices.** Rupiah pricing, QRIS and e-wallets, Bahasa Indonesia,
   and one public price list instead of credits.
3. **Measured, published accuracy.** Our WordPress verdicts are verified / probable / no evidence, and we can show
   how we decide. Publish the method and a freshness dashboard.

## Who we promote to, in order

| # | Audience | What they want | Where they are | What we offer them |
|---|---|---|---|---|
| 1 | Indonesian and SEA bug bounty hunters, CTF players, students | Recon that finds assets others miss; cheap or free | CTF teams and university clubs, Cyber Jawara, IDSECCONF, CyberArmyID, X/Twitter infosec, Telegram and Discord groups, YouTube | Free tier, cheap Hacker tier in IDR, a CTF sponsorship, `uncover` integration |
| 2 | Global hunters and recon tool users | Another source in `uncover`/subfinder; WordPress and plugin pivots | GitHub, ProjectDiscovery Discord, r/bugbounty, r/netsec, X | Provider integrations, free keys for tool authors, query cheat sheets |
| 3 | Pentest firms, SOCs and MSSPs in Indonesia | Client attack-surface discovery, bulk export, alerts | IndoSec, CYSEC Indonesia, CyberSecIndonesia, LinkedIn | Team tier, 30-day pilot, client-report export |
| 4 | WordPress ecosystem: plugin and theme vendors, agencies, hosts | Install counts, version adoption, who uses competitors' plugins | WordCamp Asia, WP Tavern, plugin-vendor communities | Technographics lists and adoption reports, under a separate brand (see guardrails) |
| 5 | CERTs, BSSN/ID-SIRTII, regulators, universities | National exposure picture, research data | Government and academic channels | Free researcher/CERT access, joint report |

Why this order: hunters are cheap to reach and make the brand, but pay little. Firms and technographics buyers pay
$250–$1,100/month (see the report). Government and data-feed deals are slow and come later.

## Phase 0: now to launch (about 8 weeks): build the assets

Nothing below needs the public search UI.

- **Name, domain and landing page with a waitlist.** One page: what it is, the three differentiators, "join the
  waitlist", and the scanner information page (who we are, what we fetch, how to opt out). The controller already
  sends an info URL and abuse email in its User-Agent (settings page), so that page has to exist before we scan at
  any volume.
- **First data report: "WordPress in Indonesia 2026/27".** Run a campaign over `.id` and Indonesian-hosted domains
  and publish **aggregates only**: share of sites on WordPress, versions in use, share on unsupported versions, top
  plugins and themes, HTTPS and certificate problems. Hooks for press: WordPress runs roughly 40% of all websites
  ([W3Techs via Barn2](https://barn2.com/blog/wordpress-market-share/); [W3Techs](https://w3techs.com/technologies/details/cm-wordpress)),
  and Wordfence counted 2,738 new WordPress vulnerabilities in Q1 2026 alone
  ([Wordfence Q1 2026](https://www.wordfence.com/blog/2026/06/quarterly-wordpress-threat-intelligence-report-q1-2026/)).
  Indonesia has 235 million internet users ([APJII 2026 via VOI](https://voi.id/en/news/575923)). Publish in
  Bahasa Indonesia and English.
- **Methodology page.** How a site becomes "verified" vs "probable", what we don't do (no logins, no exploits, no
  page bodies stored), and the opt-out. This is the credibility asset for CERTs, insurers and journalists.
- **Integrations shortlist.** Write the `uncover` provider and a subfinder source as soon as a public API exists.
  `uncover` already supports Shodan, Censys, FOFA, ZoomEye, Netlas, Criminal IP and others
  ([ProjectDiscovery docs](https://docs.projectdiscovery.io/opensource/uncover/overview.md)), so being missing from
  that list is a real gap.
- **Accounts.** X/Twitter, Mastodon (Shodan announces its sales there, which is where hunters look,
  [Shodan blog](https://blog.shodan.io/5-free-things-for-everybody/)), LinkedIn, GitHub organisation, a Telegram
  channel for Indonesian users.

## Phase 1: launch (weeks 8–12): open the search engine to the waitlist

- **Launch day, in order:** the waitlist email; a post in Bahasa Indonesia to local communities; a Show HN in
  English that leads with the WordPress report and the method, not the product; r/netsec (report) and r/bugbounty
  (tool); Product Hunt only if we have bandwidth for the day. There is no independent data on what a Show HN brings
  for a security tool; one guide claims 20K+ visits ([GCS Network](https://globalcybersecuritynetwork.com/blog/the-ultimate-launch-discovery-guide-for-cybersecurity-founders/))
  **[unverified]**.
- **Launch offer:** a cheap Hacker tier with a time-boxed launch price in IDR, the way Shodan runs its yearly $5
  lifetime sale (24-hour windows, most recently August 2025:
  [Slickdeals](https://slickdeals.net/f/18535207-shodan-lifetime-deal-is-back-for-5)). Keep it annual, not
  lifetime, until we know our costs per user.
- **Free keys for tool authors and the `uncover` PR** in the same week, so the integration is the first thing
  hunters see.
- **Free researcher/CERT access by application**, announced with the launch.

## Phase 2: months 3–12: grow and convert

| Channel | What we do | Cadence | Main audience |
|---|---|---|---|
| Data reports | One report per quarter: WordPress SEA, then per-country, then "plugin X adoption" | Quarterly | Press, CERTs, WordPress ecosystem |
| Query cheat sheets | "Find sites running plugin X", "favicon pivots", "subdomains behind shared hosting" | Every 2 weeks | Hunters |
| New-CVE posts | When a big WordPress plugin CVE lands, publish how many sites run the affected versions (aggregate) and the query to find your own | As CVEs land | Hunters, press, plugin vendors |
| Integrations | `uncover`, subfinder, Maltego, SpiderFoot; nuclei-compatible tags | Ongoing | Hunters, firms |
| Events | CTF prizes (free Pro accounts), a talk or booth at an Indonesian security conference, WordCamp Asia 2027 | See calendar | All |
| Bug bounty platforms' blogs | Guest recon guides, like the Shodan/Censys guides Intigriti and Bugcrowd already run ([Intigriti](https://www.intigriti.com/researchers/blog/hacking-tools/complete-guide-to-finding-more-vulnerabilities-with-shodan-and-censys)) | Quarterly | Hunters |
| Direct B2B | 30-day pilots for 10 Indonesian pentest firms and MSSPs; client-ready export | Monthly outreach | Firms |
| "Claim your domain" | Free monitoring for an organisation's own domains; notifications via CERT for serious exposure | Ongoing | Organisations, CERTs |

### Event calendar (check dates before booking)

| When | Event | Use |
|---|---|---|
| Dec 2026 | IDSECCONF 2026 (listed for 3 Dec; the official site still says TBA, [IDSECCONF](https://idsecconf.org/)) | Attend; meet CTF teams |
| Black Friday / year end | Our own Hacker-tier promotion | Conversion |
| ~Apr 2027 | Cyber Jawara final (the last final was 18 Apr 2026, [BINUS](https://binus.ac.id/sdg/goals/action/4-quality-education/33222-mahasiswa-binus-university-raih-juara-2-di-kompetisi-cyber-jawara-2025)) | Sponsor prizes |
| 9–11 Apr 2027 | WordCamp Asia, Penang ([WordCamp Asia](https://asia.wordcamp.org/2027/venue-visit-report-a-site-visit-to-penang-for-wordcamp-asia-2027/)); the speaker call closed 8 Nov 2026 | Attend; launch the technographics brand |
| Jul–Aug 2027 | CyberSecIndonesia, CYSEC Indonesia (2026 editions: 22 Jul and 20 Aug, Jakarta) | Talk with the year's data; B2B meetings |
| Aug 2027 | C2C CTF Bali (2026: 10–14 Aug) | Prizes for international students |
| Sep 2027 | IndoSec (2026: 15–16 Sep, Jakarta; [Help Net Security](https://www.helpnetsecurity.com/?p=366524)) | Booth or talk for MSSPs and BFSI |

## Messages

- **Hunters:** "Find the sites the others miss." Domain-first, WordPress plugins and versions, cheap in rupiah.
- **Firms and MSSPs:** "Your clients' web estate, mapped and watched." Bulk export, alerts, honest per-result
  pricing.
- **CERTs and press:** "We publish how we scan and what we find." Method, opt-out, aggregate reports.
- **WordPress ecosystem (separate brand):** "Who uses which plugin, and how fast they update."

## Guardrails

1. **Never name vulnerable sites in public.** Reports and CVE posts are aggregates. Individual notifications go to
   the owner or through the CERT, never to social media.
2. **Technographics under a separate brand and buyer journey.** Selling security fingerprints to sales teams
   unsettles the security community (see the report).
3. **No claims about competitors' sanctions or espionage.** "Regional and transparent" is enough; the report found no
   documented sanctions on Chinese engines.
4. **Legal review before scanning at scale in Indonesia** (UU ITE, UU PDP: see the report) and before publishing the
   first report. Publish the scanner information page and opt-out before the first large campaign.
5. **Don't promise L4 (ports and services) until it exists.** Phase 1 is web and WordPress.

## What to measure

| Stage | Metric | Target by month 6 **[assumption]** |
|---|---|---|
| Awareness | Report downloads, press mentions | 5,000 downloads; 5 Indonesian tech/security outlets |
| Sign-up | Waitlist, then free accounts | 1,000 waitlist; 3,000 free accounts |
| Activation | Accounts that ran 5+ searches or an API call in week one | 40% |
| Distribution | `uncover` provider merged; API calls from integrations | Merged; 20% of API traffic |
| Revenue | Paid Hacker / Pro / Team accounts | 150 / 20 / 5 |
| Conversion | Free to paid | Measure; no competitor publishes it |

## Budget sketch [assumption]

The cash-light route: about $1,500–3,000 for the first six months, covering the domain and landing page, CTF prize
accounts (no cash cost), one conference ticket or small booth, and paid promotion only for the first report. The
main cost is time: one person for about half their week on content, community and integrations.

## What the product needs before we promote it

| Need | Status |
|---|---|
| Name, domain, logo | Name decided: **en-micro Lens** on `en-micro.online` (audience: global). Logo not done |
| Public landing page and waitlist | Not built |
| Scanner information and opt-out page (the URL the controller puts in the User-Agent) | Not built; the opt-out list exists in the admin UI |
| A first campaign over Indonesian domains and an aggregate export for the report | The scanner and WordPress export exist; the report queries don't |
| Public search UI and API with keys and rate limits | Not built (the admin console only) |
| Pricing page with IDR and QRIS | Not built |
| Legal opinion on UU ITE and UU PDP | Not started |

## Open questions for you

1. ~~Name and domain~~: decided, en-micro Lens on `en-micro.online`.
2. Launch target: is roughly 8 weeks from now realistic for a public search page?
3. Is the first report allowed to be Indonesia-only, or do you want SEA from the start?
4. Who signs off on the legal review?

## Gaps in this research

- No independent figures on Indonesian bug bounty hunter numbers; only per-country leaderboards exist.
- No confirmed 2026 or 2027 dates for Cyber Jawara or BSides Jakarta.
- No data on launch-channel results (Show HN, Product Hunt) for security tools beyond vendor claims.
- No count of `.id` domains found (the registry, PANDI, would have it); we need it to size the first campaign.
