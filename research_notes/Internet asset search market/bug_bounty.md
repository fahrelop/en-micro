# Bug Bounty Market and How Hunters, Pentesters and Red Teams Use Internet Asset Search Engines

Research note (compiled 2026-12-11). Method caveat: direct page fetches were blocked in this session (cybersecuritynews.com, darkreading.com and bugcrowd.com would not resolve). All findings below come from search-result extracts of the cited pages, not full-page reads. Figures should be spot-checked against the primary reports before publication. Where a figure is older than 2024, it is flagged.

## 1. Bug bounty market size, growth and platform statistics

### Takeaway
The money actually paid out to hunters is small and concentrated: HackerOne, the largest platform, paid about $89.1M in bounties in July 2025 to June 2026, up from $81M a year earlier. Analyst estimates of "platform market" size range from about $0.85B to $3.1B (2024–2025), with forecast growth of 17–31% a year, but they define the market inconsistently. Communities are large: HackerOne claims more than 2M registered researchers. Only a few thousand earn meaningfully, so the realistic paying audience for a recon tool is the active minority, plus pentest and red-team firms.

### Cited Findings
**HackerOne (largest platform)**
- 10th annual HackerOne Security Research Report (2026; covers July 2025 to June 2026): 92,194 valid vulnerability reports and $89.1M in bounty payouts. The survey covered 111 security leaders and 408 active researchers. — [HackerOne Security Research Report 2026](https://www.hackerone.com/report/hacker-powered-security); [Stingrai summary](https://www.stingrai.io/blog/bug-bounty-statistics-2026)
- HackerOne materials call this an 18% increase. An independent analysis notes that $81M to $89.1M is only about 10%, so the 18% may use a different baseline. This is unresolved. — [Medium analysis](https://medium.com/@riyalimba/i-read-hackerones-new-report-so-you-don-t-have-to-here-s-the-one-number-that-matters-f73923684399); [SourceSecurity](https://www.sourcesecurity.com/news/hackerone-security-research-report-ai-bug-co-1709115888-ga.1791546210.html)
- 2026 report theme, "exposure debt": the backlog of valid reports awaiting a fix grew 131% between 2024 and 2026. — [HackerOne blog](https://www.hackerone.com/blog/exposure-management-find-to-fix-gap-2026)
- 2026 report: 85% of surveyed researchers are developing their AI skills. Nearly three-quarters say AI meaningfully increased their valid findings. — [SourceSecurity](https://www.sourcesecurity.com/news/hackerone-security-research-report-ai-bug-co-1709115888-ga.1791546210.html)
- 9th report (July 2024 to June 2025): $81M paid (+13% YoY). The top 100 programs paid $51M and the top 10 paid $21.6M. The average bounty was $1,090 (+4%). More than $2.1M was paid for AI vulnerabilities (+339%). The top 100 hunters earned $31.8M collectively. — [HackerOne press release](https://www.hackerone.com/press-release/hackerone-report-finds-210-spike-ai-vulnerability-reports-amid-rise-ai-autonomy); [SC World](https://www.scworld.com/brief/hackerone-bug-bounties-increase); [Red Hot Cyber](https://www.redhotcyber.com/en/post/100-bug-researchers-32-million-hackerone-ai-bugs-are-on-the-rise)
- An average of about $42K per program per year is consistent with roughly 1,950 programs (2025 report). This is per program, not per hunter. — [Medium analysis](https://medium.com/@riyalimba/i-read-hackerones-new-report-so-you-don-t-have-to-here-s-the-one-number-that-matters-f73923684399)
- Community size: "over 2 million" researchers (HackerOne community page). An older Dark Reading quote from CEO Mickos (undated, pre-2024) said only about 5,000 of the signed-up hackers were "doing well". — [HackerOne community](https://www.hackerone.com/community); [Dark Reading "1% problem"](https://www.darkreading.com/vulnerability-management/bug-bounties-continue-to-rise-but-market-has-its-own-1-problem)
- Millionaires (OLDER, 2023): 30 hackers had earned more than $1M on HackerOne, and one had passed $4M. Also older: hackers surpassed $300M in all-time earnings on HackerOne. — [Red Hot Cyber / HackerOne coverage](https://www.redhotcyber.com/?p=135497); [HackerOne press release](https://www.hackerone.com/press-release/hackers-surpass-300-million-all-time-earnings-hackerone-platform)

**Bugcrowd**
- "Inside the Mind of a Hacker 2026" (9th edition, released Jan 27, 2026) surveyed more than 2,000 hackers. Findings: 82% use AI in their workflow; 72% say team collaboration gives better results; 61% find more criticals in teams; 89% are aged 18–34; 5% are women; 85% say reporting a critical matters more than the money. — [Bugcrowd report PDF](https://www.bugcrowd.com/wp-content/uploads/2026/01/Inside-the-Mind-of-a-Hacker-2026.pdf); [Bugcrowd press release](https://www.bugcrowd.com/press-release/bugcrowd-report-unveils-the-era-of-human-augmented-intelligence-as-ai-adoption-climbs-to-82/); [Infosecurity Magazine](https://www.infosecurity-magazine.com/news/over-80-of-ethical-hackers-now-use/)
- Bugcrowd "Inside the Mind of a CISO 2025" (Sept 23, 2025): hardware vulnerabilities up 88% and network vulnerabilities up 2x. 81% of researchers encountered new hardware vulnerabilities in the past 12 months. This is relevant to the L4/IoT port-scanning phase. — [Bugcrowd press release](https://www.bugcrowd.com/press-release/bugcrowd-reports-an-88-increase-in-hardware-vulnerabilities-and-a-2x-spike-in-network-vulnerabilities-2025-ciso-report-reveals/); [SecurityBrief UK](https://securitybrief.co.uk/story/bugcrowd-report-reveals-surge-in-hardware-network-risks)
- Bugcrowd has acquired Mayhem Security and launched "Savant Pathseeker" (agentic pentesting), which shows platforms are moving into AI automation. — [Bugcrowd site](https://www.bugcrowd.com/resources/report/inside-the-mind-of-a-hacker/)

**Other platforms (mostly third-party figures, which conflict)**
- Intigriti: 100,000+ researchers in 180+ countries (2024 review). Another source says 150K+. — [Training Camp](https://trainingcamp.com/articles/the-best-bug-bounty-websites-in-2026-a-researchers-guide-to-hackerone-bugcrowd-and-beyond/); [Cyble](https://cyble.com/knowledge-hub/bug-bounty-platforms-for-ethical-hackers/)
- YesWeHack: 50K+ researchers in one source and 160K+ in another. — [Cyble](https://cyble.com/knowledge-hub/bug-bounty-platforms-for-ethical-hackers/); [guptadeepak.com](https://guptadeepak.com/tools/top-5-bug-bounty-platforms-2026/)
- Synack: about 1,500+ vetted researchers (Synack Red Team). Average payouts are quoted at more than $2,500, or $2K–$10K (third-party estimates). — [cipherssecurity](https://cipherssecurity.com/best-bug-bounty-platforms-2026/)
- Immunefi (Web3): $100M+ to more than $140M cumulative payouts across 650+ protocols (figures conflict). Another estimate puts about $11M paid in 2025. — [Training Camp](https://trainingcamp.com/articles/the-best-bug-bounty-websites-in-2026-a-researchers-guide-to-hackerone-bugcrowd-and-beyond/); [sqmagazine](https://sqmagazine.co.uk/smart-contract-bug-bounties-statistics/)
- Standoff Bug Bounty (Positive Technologies, Russia/CIS regional): 32,000 registered hunters at the end of 2025 (+74% in 2025). 32% of finds were high or critical. Content platforms took the largest share of payouts (24%). — [PT Security](https://global.ptsecurity.com/en/research/analytics/standoff-bug-bounty-in-review-2025); [PT news](https://global.ptsecurity.com/about/news/standoff-bug-bounty-year-end-results-32-of-finds-are-high-and-critical-level-vulnerabilities)

**Indonesia / SEA**
- Indonesia's BSSN has run a Voluntary Vulnerability Disclosure Program (VVDP) since 2019, recognising "bug hunter resmi" (official bug hunters). A 2025 "VVIP" (Vulnerability Identification Program) appears in researcher profiles; its details are not confirmed. — [SIP Law Firm](https://siplawfirm.id/resources/kode-etik-bug-hunter-beserta-regulasinya)
- Indonesia's education ministry ran a Bug Bounty 2024 programme for local hunters. — [RRI](https://rri.co.id/en/technology/2320740/indonesia-advances-cyber-resilience-in-education-through-bug-bounty-program)
- Indonesian digital bank Superbank runs a public programme on YesWeHack paying $150–$2,000 by severity. YesWeHack exhibited at IndoSec 2025 in Jakarta. CyberArmyID is a local Indonesian platform with a public leaderboard. — [YesWeHack Superbank](https://yeswehack.com/programs/superbank-public-bug-bounty-program); [YesWeHack IndoSec 2025](https://www.yeswehack.com/page/yeswehack-returns-to-indosec-2025); [CyberArmyID deck (2022, older)](https://isg.stei.itb.ac.id/wp-content/uploads/2022/10/CyberArmyID-Deck-2022-1.pdf)
- Indonesian payouts are low (Superbank caps at $2,000), which suggests local hunters are price-sensitive.

**Analyst market-size estimates (inconsistent definitions)**
- $3.1B in 2024, 21.3% CAGR to $18.5B in 2030 (secondary blog summary). — [Odoo market insights blog](https://marketinsights.odoo.com/blog/news-2/bug-bounty-platforms-market-growth-trends-and-forecast-122)
- $1.1B in 2025 to $5.8B in 2034 (18.2% CAGR). — [Market Intelo](https://marketintelo.com/report/bug-bounty-platform-market)
- $1.76B in 2025 to about $7.7B in 2035. — [Global Growth Insights](https://www.globalgrowthinsights.com/market-reports/bug-bounty-platforms-market-116066)
- $1.86B in 2025, 31.4% CAGR 2026–2034. — [Growth Market Reports](https://growthmarketreports.com/report/bug-bounty-platform-market)
- Lucintel: 17.0% CAGR 2024–2030. — [MarketResearch.com/Lucintel](https://www.marketresearch.com/Lucintel-v2747/Bug-Bounty-Platforms-Trends-Forecast-39743038)
- "Crowdsourced security" is as low as $242.5M in 2025 in one report. — [GII Research](https://www.giiresearch.com/report/sky2068869-crowdsourced-security-market-size-share-growth.html)
- Intigriti's blog cites a $1.52B 2024 estimate (third party). — [Intigriti](https://www.intigriti.com/blog/business-insights/rising-bug-bounty-programs-the-last-line-of-defense-against-growing-cyber-threats)

### Inferences
- Platform revenue (SaaS and service fees charged to companies) is likely several times larger than the bounty pool. HackerOne's roughly $89M bounty pool plus perhaps $100–300M across all other platforms suggests global hunter income of a few hundred million dollars a year. This is an inference, not a sourced total.
- Income is power-law distributed: the top 100 HackerOne hunters took $31.8M of $81M (about 39%). The pool of hunters who would pay $50–$1,000+ a year for recon data is likely in the tens of thousands, not millions.
- Pentest and red-team consultancies, plus ASM/EASM buyers, are likely the larger revenue pool for a search engine, with hunters acting as the "prosumer" funnel and community evangelists.
- Rising AI and agentic use (82% Bugcrowd; 85% HackerOne) means demand is shifting toward API and bulk access that automated pipelines can consume, rather than web-UI queries.

### Gaps
- No primary 2024–2026 totals for Bugcrowd, Intigriti, YesWeHack, Synack or Open Bug Bounty payouts were found. Open Bug Bounty statistics were not found at all.
- No current (2024–2026) count of HackerOne $1M+ earners; the latest found is the 2023 figure of 30.
- No SEA-wide platform data (Vietnam, Philippines, Malaysia, Singapore) and no CyberArmyID 2024–2026 statistics.

## 2. How hunters do recon, and which search engines they use and why

### Takeaway
Recon follows a standard pipeline: seed domains and orgs, then subdomains (passive: subfinder, amass, crt.sh, Chaos, SecurityTrails), then DNS resolution, live HTTP probing and tech fingerprinting (httpx), then ports (naabu), then vulnerability templates (nuclei). Internet search engines (Shodan, Censys, FOFA, ZoomEye, Netlas, Hunter.how) are used mainly for pivoting: favicon hash, TLS certificate, title or body string, ASN/org. They surface assets that DNS enumeration misses, such as origin IPs behind a CDN or orphaned panels. They are also used to find vulnerable hosts quickly when a new CVE drops. Hunters usually combine several engines through ProjectDiscovery's `uncover`. Shodan wins on price, history and community recipes; Censys on freshness and certificates; FOFA on fingerprint depth and Chinese/Asian IP coverage.

### Cited Findings
- The canonical ProjectDiscovery chain is `subfinder -d <domain> | httpx -silent | nuclei -t ...`. Subfinder is passive subdomain enumeration. Chaos is an internet-wide asset dataset for bug bounty programmes, updated weekly and resolved with shuffledns/dnsx plus httpx. Uncover queries Shodan, Censys and FOFA (and others) for exposed hosts. — [ProjectDiscovery docs](https://docs.projectdiscovery.io/opensource/); [PD blog: Chaos API](https://projectdiscovery.io/blog/introducing-chaos-bug-bounty-recon-data-api); [PD blog: one-shot recon](https://projectdiscovery.io/blog/building-one-shot-recon)
- Full hunter workflows (subfinder/amass, then httpx, then naabu, then nuclei and fuzzing) are documented in community write-ups. — [InfoSecWriteups workflow](https://infosecwriteups.com/my-complete-bug-bounty-hunting-workflow-every-command-i-use-step-by-step-68484276471f); [YesWeHack recon series: subdomain enumeration](https://www.yeswehack.com/learn-bug-bounty/subdomain-enumeration-expand-attack-surface)
- Favicon-hash pivoting (mmh3) uses each engine's own syntax: Shodan `http.favicon.hash:<hash>`; Censys `services.http.response.favicons.hashes:` (also MD5/SHA256); FOFA `icon_hash="..."`. The tool favinfo generates queries for Shodan, FOFA, Censys, ZoomEye and Quake from one hash. This surfaces login panels with no DNS record. — [InfoSecWriteups favicon](https://infosecwriteups.com/how-to-find-subdomains-using-shodan-and-the-favicon-hash-trick-ac01741b0fb5); [favinfo](https://awesome.ecosyste.ms/projects/github.com%2Frix4uni%2Ffavinfo); [SANS ISC diary, June 2026](https://isc.sans.edu/diary/Adding+some+Automation+to+the+faviconico+method+of+Host+Recon/33110/)
- Favicon caveats: large organisations use different favicons across sites, and shared CDN or load-balancer favicons cause false matches. — [SANS ISC](https://isc.sans.edu/diary/Adding+some+Automation+to+the+faviconico+method+of+Host+Recon/33110/)
- Intigriti's hunter guide teaches Shodan and Censys dorks and says the same methods apply to FOFA, Netlas and ZoomEye. — [Intigriti guide](https://www.intigriti.com/researchers/blog/hacking-tools/complete-guide-to-finding-more-vulnerabilities-with-shodan-and-censys)
- Nuclei templates embed `shodan-query` and `fofa-query` metadata, so each new CVE template carries a search-engine dork for finding exposed instances. Community templates often appear within hours of disclosure, and PD's own team has shipped a detection within 24 hours. PD is using AI to auto-generate templates from new CVEs; the generated Shodan/FOFA query fields often needed fixing. — [PD blog: AI templates](https://projectdiscovery.io/blog/future-of-automating-nuclei-templates-with-ai); [PD blog: template reliability](https://projectdiscovery.io/blog/open-by-design-trusted-by-enterprises-how-we-keep-nuclei-templates-reliable-at-scale); [AppSec Santa](https://www.appsecsanta.com/nuclei)
- Engine positioning:
  - Censys claims 100% of its services were rescanned within 2 days, against 25% for Shodan and 0.7% for ZoomEye (vendor claim), with new services visible in about 24h (8.9h median, vendor claim). — [Censys blog](https://censys.com/blog/the-importance-of-poppin-fresh-data/); [warbrief comparison 2026](https://warbrief.live/censys-vs-shodan-threat-hunting-comparison-2026/)
  - Shodan is favoured for cheap, wide lookups, multi-year history and a large community of published dorks. Its web UI shows the last 30 days. — [warbrief](https://warbrief.live/censys-vs-shodan-threat-hunting-comparison-2026/); [hackerdna](https://hackerdna.com/blog/how-to-use-shodan)
  - FOFA is useful for Chinese IP space and IoT/web fingerprinting, but results can be days or weeks old. — [scansearch FOFA alternatives](https://scansearch.net/en/articles/best-fofa-alternatives/)
- Academic comparisons: a 2021 NDSS/MADWeb study found Shodan slightly faster to index (20% of planted tokens visible within 5h versus 15h for Censys) (OLDER). Another study found Censys had fewer stale entries, especially for certificates. — [MADWeb 2021 paper](https://www.ndss-symposium.org/wp-content/uploads/madweb2021_23009_paper.pdf); [ResearchGate IoT comparison](https://www.researchgate.net/publication/418419989_Comparative_analysis_of_Shodan_and_Censys_platforms_for_assessing_IoT_exposure)
- USENIX Security 2025: Nuclei rated 95% of Shodan's banner/version-based vulnerability tags as false positives, while payload-based detections were mostly confirmed. — [USENIX Sec '25 paper](https://www.usenix.org/system/files/usenixsecurity25-huang-szu-chun.pdf)

### Inferences
- The web-fingerprinting-first strategy fits how hunters work. Their highest-value pivots are HTTP-layer: favicon hash, title, body and header strings, TLS certificate SAN/issuer, JARM/JA4, and technology/product fingerprints. FOFA-style rich fingerprint syntax is a differentiator.
- Being supported in `uncover` (and in subfinder as a source), and publishing nuclei-compatible query fields, is close to mandatory for adoption. Hunters rarely use a web UI in isolation.
- Version-banner CVE matching alone is noisy (95% FP per USENIX). Offering verified or active-check tags, or clearly labelling "banner-inferred", would address a known trust gap.

### Gaps
- No Reddit/X primary threads were retrievable, so hunter preference rankings are inferred from guides and comparison blogs.
- No direct data on Hunter.how or ZoomEye usage share among hunters.

## 3. What hunters pay for tools: free vs paid, willingness to pay

### Takeaway
Hunters are highly price-anchored by Shodan's $49 one-time lifetime membership, which is regularly discounted to $1–$5 (Black Friday and anniversary sales). That membership gives 100 query credits and 100 scan credits a month. Subscription tiers jump to $69/month (Shodan Freelancer), $119/month (FOFA entry plan) and paid Censys credits. Free tiers are tight: Censys Free gets 100 credits a month and 1 page of results; Netlas Community gets 50 requests a day for non-commercial use. A cheap lifetime or low-monthly tier with real API access, plus pay-as-you-go result packs, matches observed behaviour.

### Cited Findings
- Shodan: Membership is a $49 one-time payment with 100 query and 100 scan credits a month. Freelancer is $69/month (10K query credits). Small Business is $359/month (200K). Corporate is $1,099/month (unlimited query credits). 1 query credit = 100 results downloaded. — [Shodan billing](https://account.shodan.io/billing); [Shodan help: credit types](https://help.shodan.io/the-basics/credit-types-explained); [Shodan book](https://book.shodan.io/getting-started/platform/)
- Shodan lifetime deals: $5 (Black Friday 2017), $1 (2019 10-year anniversary), $4 (2021), $5 (July 2023), $5 for 24h (August 2025). The sale recurs annually and is widely shared on deal sites. — [Slickdeals 2025](https://slickdeals.net/f/18535207-shodan-lifetime-deal-is-back-for-5); [OzBargain 2017](https://ozbargain.com.au/node/343752); [Home Assistant forum 2019](https://community.home-assistant.io/t/expired-shodan-lifetime-membership-on-sale-for-1-down-from-49/150158); [Veeam community](https://community.veeam.com/cyber-security-space-95/shodan-discount-today-2950)
- FOFA (English site): the entry plan is $119/month with 80K query credits, up to 800K results a month, 61 query syntaxes, 29 API fields, 1 request/second, host aggregation API, fingerprint rules and 1 user. Higher tiers go up to 9M results a month and 5 users, and a custom tier allows commercial use. Pay-as-you-go F-points cost 10K for $6, 100K for $60 and 400K for $200, at 1 F-point = 1 result. Payment is via PayPal. — [FOFA pricing](https://en.fofa.info/vip)
- Censys (2025 restructure): Solo and Teams were folded into Starter, leaving the tiers Free, Starter and Enterprise. Free and Starter get 100 credits a month, which expire. Free is limited to 1 page of 100 results; Starter allows up to 500 results per query. A first page of a standard query costs about 5 credits on Starter. Community users complain that development and testing burn credits. — [Censys docs: free/starter credits](https://docs.censys.com/docs/platform-credits-free-starter); [Censys transition guide](https://docs.censys.com/docs/transition-guides-for-free-solo-and-teams-subscribers); [Censys community thread](https://community.censys.com/censys-platform-q-a-58/want-to-pay-for-censys-but-developing-is-a-massive-credit-burden-535)
- Netlas: the free Community tier includes API access, about 50 requests a day, for non-commercial use only. ZoomEye API access requires a paid plan; its Personal plan is listed at $190/year by an aggregator (unverified). — [Netlas vs ZoomEye](https://netlas.io/blog/netlas_vs_zoomeye/); [apis.io Netlas](https://apis.io/providers/netlas/); [SourceForge ZoomEye](https://sourceforge.net/software/product/ZoomEye/)
- Hunter.how: a free daily search quota per account, plus monthly paid plans. — [Hunter-How GitHub](https://github.com/Hunter-How/Support)
- ProjectDiscovery Chaos provides free subdomain data for public bug bounty programmes. — [PD blog](https://projectdiscovery.io/blog/introducing-chaos-bug-bounty-recon-data-api)

### Inferences
- Willingness to pay splits into roughly three tiers: (a) the mass of hobbyists and emerging-market hunters (e.g. Indonesia, where bounties cap around $2K), who expect free or less than $10 one-time; (b) serious full-time hunters, who will pay about $50–$120/month for API volume; (c) pentest and red-team firms, who pay hundreds to thousands per month and need commercial-use licensing. Netlas's free tier is non-commercial, which excludes paid hunting and commercial use.
- Pay-per-result packs (FOFA F-points) suit bursty, CVE-driven demand from hunters.

### Gaps
- No survey data on hunters' actual annual tool spend; Bugcrowd and HackerOne reports don't publish this in the retrieved extracts.
- FOFA's tier names and prices above the $119 plan, and current Censys Starter dollar pricing, could not be confirmed.

## 4. Pain points with current engines

### Takeaway
The recurring complaints are data freshness (Shodan's weekly crawl and 30-day window; FOFA results days or weeks old), credit and result caps (Censys Free gets 1 page; credits expire; development burns credits), costly jumps between tiers, noisy version-based vulnerability tagging, and duplicated, competitive CVE races where speed matters. Regional coverage differs: FOFA is strong on China, while Western engines are thinner there. Scope mapping is manual (from org or ASN to in-scope assets).

### Cited Findings
- Freshness: Shodan crawls at least weekly and shows the last 30 days. FOFA can be days or weeks old. Censys markets freshness as a differentiator (vendor claims). — [scansearch Shodan alternatives](https://scansearch.net/en/articles/best-shodan-alternatives/); [scansearch FOFA alternatives](https://scansearch.net/en/articles/best-fofa-alternatives/); [Censys blog](https://censys.com/blog/the-importance-of-poppin-fresh-data/)
- "Shodan alternatives for fresher scans and free API access" is its own content category, which indicates demand on both freshness and free API. — [SaaSSwitcher](https://www.saasswitcher.com/blog/shodan-alternatives)
- Credit and export limits: Censys Free gets 1 page of 100 results; Starter gets 500 results per query; credits expire monthly; users report a "massive credit burden" when building tools. Shodan Membership gets 100 query credits a month (about 10K results). — [Censys docs](https://docs.censys.com/docs/platform-credits-free-starter); [Censys community](https://community.censys.com/censys-platform-q-a-58/want-to-pay-for-censys-but-developing-is-a-massive-credit-burden-535); [Shodan billing](https://account.shodan.io/billing)
- Accuracy: 95% of Shodan's banner-based vulnerability tags were judged false positives by Nuclei verification. — [USENIX Sec '25](https://www.usenix.org/system/files/usenixsecurity25-huang-szu-chun.pdf)
- Favicon or fingerprint false matches via shared CDNs; multiple favicons per org reduce recall. — [SANS ISC](https://isc.sans.edu/diary/Adding+some+Automation+to+the+faviconico+method+of+Host+Recon/33110/)
- New-CVE speed: templates and dorks circulate within hours, so the value of a search engine depends on index freshness at that moment. — [PD blog](https://projectdiscovery.io/blog/future-of-automating-nuclei-templates-with-ai)
- Backlog growth (+131% unresolved reports 2024–2026) and AI-generated report volume raise competition and duplicate rates on platforms. — [HackerOne blog](https://www.hackerone.com/blog/exposure-management-find-to-fix-gap-2026)

### Inferences
- Openings for a new entrant:
  - fast rescans of HTTP assets, with "last seen" timestamps per field;
  - historical snapshots (which assets appeared or disappeared, useful for finding newly exposed assets before other hunters);
  - generous API and export limits at the low tier;
  - scope import from HackerOne, Bugcrowd and Intigriti programme lists, mapped to certificates, ASN and favicons;
  - CVE-to-query alerts within hours;
  - better SEA (Indonesia) coverage plus local payment methods.
- Monitoring and alerting on new assets for a programme's scope may be worth more to hunters than one-off search, since being first to a new asset beats competition.

### Gaps
- No primary Reddit or X evidence retrieved on complaints. Regional coverage gaps (e.g. Indonesian IP space) were not measured by any source found.
- No sourced data on hunter duplicate rates.

## 5. Legal and ethical aspects affecting tool use

### Takeaway
Passive querying of third-party scan data is generally considered low-risk and stays within programme rules, since it touches no target. Active scanning such as port scanning or nuclei runs must stay within programme scope and rate limits. Safe harbor covers only the programme owner's own assets, not third-party infrastructure discovered through pivots. US DOJ's 2022 CFAA policy deprioritises prosecuting good-faith research, but it is not enforceable law. In Indonesia, BSSN's VVDP gives some formal recognition, while the law (UU ITE) still emphasises authorisation.

### Cited Findings
- DOJ May 2022 CFAA charging policy: prosecutors should decline cases of good-faith security research. It is prosecutorial policy, not a legal defence (per Orin Kerr). Grey areas remain for unsolicited research with no programme. — [Krebs](https://krebsonsecurity.com/2022/06/what-counts-as-good-faith-security-research/); [Foley](https://www.foley.com/insights/publications/2022/06/new-doj-cfaa-enforcement-policy-white-hat/); [MoFo](https://www.mofo.com/resources/insights/220525-cyber-crime-charging-policy); [Intigriti news](https://intigriti.com/blog/news/us-justice-department-no-longer-bring-charges-against-good-willed-security-researchers) (2022, OLDER but still the operative policy as far as found)
- A safe harbor statement binds only the issuing organisation; third parties (e.g. a hosting provider of an asset found through pivoting) are not bound. — [MIT handout](https://61600.csail.mit.edu/2024/handouts/BUlaw.pdf)
- ProjectDiscovery bounty workflows include configurable rate limiting, and community guidance stresses staying within scope. — [PD blog: one-shot recon](https://projectdiscovery.io/blog/building-one-shot-recon)
- Indonesia: BSSN's VVDP (since 2019) recognises official bug hunters. A law-firm guide says the practical line is authorisation: do not access or exfiltrate personal data. — [SIP Law Firm](https://siplawfirm.id/resources/kode-etik-bug-hunter-beserta-regulasinya)
- Netlas's free tier is non-commercial, so licensing terms affect paid hunters and consultancies. — [apis.io Netlas](https://apis.io/providers/netlas/)

### Inferences
- A search engine should help hunters stay in scope: a scope filter, flagging assets that are outside a programme's declared scope, and showing hosting ASN or owner so third-party infrastructure is visible.
- Clear commercial-use licensing for pentest firms (versus personal or hobby tiers) is a commercial lever, as FOFA and Netlas already use.
- An operator running its own L4 scanning will need opt-out handling, abuse contacts and published scanner IPs. This is not sourced here; it falls under the adjacent researcher's scope.

### Gaps
- No sourced specifics on how HackerOne or Bugcrowd scope templates treat port scanning or automated scanning. The safe-harbor template language was not retrieved.
- No EU or SEA (beyond Indonesia) legal analysis retrieved; no analysis of Indonesia's PDP law in relation to scan data.
