# Western/International Internet-Scanning Search Engines: Competitor Profiles

Research date: 2026-12-11. Method note: vendor sites (account.shodan.io, censys.com, netlas.io, criminalip.io, leakix.net, onyphe.io) could NOT be fetched directly from this research environment (DNS blocked by session network policy). All findings below come from web-search result summaries of vendor pages, vendor docs, GitHub issues, academic papers and third-party reviews. Prices should be re-verified on live vendor pricing pages before publication. Items marked "[background, unsourced]" come from general domain knowledge and were not verified this session; they are listed only in Inferences/Gaps.

## Exact current pricing and limits per tier

### Takeaway
Publicly priced self-serve tiers cluster around three price points: a cheap entry tier (~$50-100/mo or one-time), a mid "business" tier (~$200-600/mo) and a ~$800-1,100/mo "corporate" tier, with enterprise/data-license by quote. Shodan's lifetime $49 Membership remains the cheapest entry; Censys moved to a credit model (Free 100 credits, Starter $79, Starter Pro $599); Criminal IP collapsed its tiers into a single $99 Starter plan; GreyNoise, ONYPHE (largely), Driftnet Explore and Censys ASM are quote-based.

### Cited Findings

**Shodan**
- Plans: Membership $49 one-time (100 query credits + 100 scan credits per month); Freelancer $69/mo (10,000 query credits, 5,120 scan credits, up to 1M results); Small Business $359/mo (200,000 query credits, 65,536 scan credits/monitored IPs); Corporate $1,099/mo (unlimited query credits, 327,680 scan credits) — [Shodan billing page (via search)](https://account.shodan.io/billing); [Medium/osintph 2026 free-tier comparison](https://osintph.medium.com/which-osint-search-engine-free-tier-actually-works-in-2026-shodan-vs-censys-vs-zoomeye-vs-fofa-7e69293624c9); [SoftwareSuggest](https://www.softwaresuggest.com/shodan)
- Caveat: the indexed snippet of the official billing page appears old (indexed ~1,592 days ago per search metadata); a page read in late Nov 2026 still listed the same monthly prices. One source lists Small Business as "up to 20M results" — inconsistency flagged — [Shodan billing](https://account.shodan.io/billing); [mkultraman review](https://www.mkultraman.com/cyber/pentesting/tools/shodan/)
- Feature gating: as of Oct 2026 the `vuln:` (CVE) filter requires Small Business ($359/mo) or higher; the `tag:` filter is Corporate-only — [Warbrief 2026 Censys vs Shodan](https://warbrief.live/censys-vs-shodan-threat-hunting-comparison-2026/) (third-party; verify)
- Enterprise tiers: Shodan has a separate Corporate API and Enterprise Data License product line (product comparison: Free | Membership | Corporate API | Enterprise Data License) — [Shodan Enterprise product comparison](https://enterprise.shodan.io/product-comparison)

**Censys (Censys Platform)**
- Free: 100 credits/month, unused credits expire at month end; Free and Starter users also get five free Platform actions per day — [Censys docs: Credits for Free and Starter users](https://docs.censys.com/docs/platform-credits-free-starter)
- For Free and Starter users all UI and API actions cost one credit each — [Censys docs](https://docs.censys.com/docs/platform-credits-free-starter)
- Starter: $79/mo, 500 credits/month, 2 Collections, 10 asset tags; Starter Pro: $599/mo, 4,000 credits/month, 4 Collections, 25 tags — [Censys blog: Introducing Starter Subscriptions](https://censys.com/blog/introducing-censys-starter-subscriptions/); [Censys docs: Starter Subscriptions](https://docs.censys.com/docs/platform-starter-subscriptions)
- Starter credits have a one-month rollover; credit packs can no longer be purchased — [Censys docs](https://docs.censys.com/docs/platform-starter-subscriptions)
- Enterprise: unlimited Platform UI usage, credits used only for API; ASM pricing is by quote — [Censys docs](https://docs.censys.com/docs/platform-credits-free-starter); [shattered.io ASM pricing analysis](https://shattered.io/attack-surface-management-tools-censys-xpanse-defender-easm-crowdstrike-tenable-2026/)
- Older third-party sources still cite "250 free API queries/month" and "1 week of history on free tier" — this reflects the legacy Censys Search product and is likely outdated — [saasswitcher Shodan alternatives](https://www.saasswitcher.com/blog/shodan-alternatives)
- A Censys changelog entry dated Nov 2, 2026 exists (content not retrieved) — [Censys docs changelog](https://docs.censys.com/changelog/november-2-2026)

**Netlas**
- Official page (via search): Business = 10K requests/day, up to 1M results per download, 25M results/month, $207.50/mo billed annually; Corporate = unlimited requests/day, higher Attack Surface Discovery node limits, Private Scanner up to 327,680 targets/month — [Netlas pricing](https://netlas.io/pricing/)
- Conflicting/older figures: Business $249/mo and Corporate $830/mo — [Netlas blog: Netlas vs Shodan](https://netlas.io/blog/netlas_vs_shodan/); Corporate $830/mo annual — [DomScan Netlas review](https://domscan.net/reviews/netlas)
- Free (Community) and lower paid tiers (Starter/Freelancer-type) exist but exact current limits were not retrieved — see Gaps.

**Criminal IP (AI Spera, Korea; distributed e.g. via Megazone Cloud on AWS Marketplace)**
- Plans unified: Lite/Medium/Pro replaced by a single Starter plan at $99/mo (10% discount annual); large-scale/advanced users directed to Enterprise; legacy subscribers keep plans until period end (notice says "before September 4", year not stated) — [Criminal IP notice: Plans Unified](https://www.criminalip.io/knowledge-hub/notice/29346)
- Previous prices: Lite $65, Medium $349, Pro $1,089/mo; academic discounts via OnTheHub (e.g., Medium as low as $104.70 for 3 months at one university) — [OnTheHub Criminal IP Medium](https://e5.onthehub.com/WebStore/OfferingDetails.aspx?o=6c99b47c-6d86-ef11-816a-000d3af41938&pmv=cafff21f-517b-ef11-8169-000d3af41938&ws=c72773a0-e981-de11-8cd1-0030487d8897&vsro=8); [AWS Marketplace listing](https://aws.amazon.com/marketplace/pp/prodview-47v7smzvlnlto)

**LeakIX**
- Tiers: Anonymous; Free €0/mo (3,000 API requests, 15-day result delay); Bounty Hunter €25/mo; Enterprise €350/mo (300,000 requests, commercial use, critical and RCE plugins). API limited to 1 request/second; each downloaded result counts as one request — [LeakIX plans](https://leakix.net/plans)
- Paid tiers remove the delay and add alerting and monitored resources — [Gracker LeakIX overview](https://gracker.ai/cybersecurity-tools/leakix)

**ONYPHE (France)**
- Beta pricing page lists EUR plans ex-VAT measured in results/month: Butterfly View 29€ (one-time, 6 months), Starter Lynx View 199€/mo, Pro Lion View 499€/mo, Eagle View 999€/mo, Griffin View 1,499€/mo — [ONYPHE beta pricing](https://beta.onyphe.io/pricing)
- Conflicting: a 2026 review says pricing is custom/contact sales for ASM and CTI views, ~1 req/sec rate limit on all views — [European Purpose ONYPHE review 2026](https://europeanpurpose.com/tool/onyphe); OSINTBench lists Eagle $10/mo and Whale $50/mo (likely wrong/outdated) — [OSINTBench](https://osintbench.com/tools/onyphe/); AlternativeTo lists $59 one-time and $99-$999/mo (≈6 years old) — [AlternativeTo](https://alternativeto.net/software/onyphe/about/)

**GreyNoise (adjacent)**
- Community plan free, up to 50 unique IP lookups/day via Community API — [GreyNoise Community plan](https://lb.greynoise.io/plans/community)
- Paid pricing not published; quote-based, at least one core module required; aggregator prices ($299/mo, $12 "Professional") conflict with vendor statements and are unreliable — [OSINTBench GreyNoise](https://osintbench.com/tools/greynoise/); [Comparisec](https://www.comparisec.com/vendors/threat-intelligence/greynoise); [Reviewgalore](https://reviewgalore.com/reviews/greynoise-intelligence)

**Driftnet**
- Free: 1,000 API queries/mo, one saved project; Indie: 10,000 API calls/mo, 5 saved projects, commercial use; Pro: 200,000 API calls/mo, email support, onboarding call, linked accounts. Dollar prices not visible in snippet — [Driftnet pricing](https://driftnet.io/pricing)
- Driftnet Explore (enterprise) priced on request; bulk/custom feeds sold separately — [Driftnet feeds](https://driftnet.io/feeds); [CyberSecTools Driftnet Explore](https://cybersectools.com/tools/driftnet-explore.md)

**BinaryEdge** — no pricing; service shut down 31 March 2025 (see shutdowns section).

**Newer entrants**
- Modat Magnify (launched Mar 2025): Free, Practitioner €20/mo, Professional €60/mo, Business €400/mo, Enterprise custom — [GlobeNewswire launch release](https://www.globenewswire.com/news-release/2025/03/13/3042289/0/en/Modat-launches-premier-product-Modat-Magnify-for-Cybersecurity-Professionals.html); a later directory listing shows free tier = 300 search queries/month and omits Business — [only-eu.eu](https://only-eu.eu/en/categories/cybersecurity/modat-magnify/)
- Hunt.io: no free plan (2-week free trial); Researcher tier $199/license/mo billed annually with unlimited queries, C2 activity, AttackCapture — [Hunt.io pricing](https://hunt.io/pricing)
- FullHunt (attack-surface/internet search): Free, $149/mo, $1,499/mo console plans — [FullHunt pricing](https://fullhunt.io/pricing/console/)

### Inferences
- Shodan's $49 lifetime Membership and Censys's $79 Starter are the reference "prosumer" anchors; any new entrant must beat ~$50-100 entry price or offer a materially better free tier.
- There is a recurring ~$1,000-1,100/mo "corporate" ceiling (Shodan $1,099, legacy Criminal IP Pro $1,089, ONYPHE Eagle 999€) before shifting to quote-only enterprise/data licensing.
- Industry is converging on credit-based metering (Censys, Shodan query credits, Driftnet API calls, LeakIX requests), and on gating CVE/vuln filters behind mid-tier plans.

### Gaps
- Live vendor pricing pages could not be fetched; Shodan billing snippet appears stale; Netlas Community/Starter limits, Driftnet dollar prices, Criminal IP free-tier and Starter credit amounts, and ONYPHE's definitive current plans remain unverified.
- Validin (passive DNS/host-response search) pricing: no results found.
- Censys Nov 2026 changelog content not retrieved — may contain pricing/credit changes.

## Data coverage, query language, API/integrations — and what each is best at / user complaints

### Takeaway
Censys has the strongest published evidence on port breadth and freshness (daily scanning of ~200 ports plus coverage of most of the 65K port space, per its 2025 SIGCOMM paper); Shodan wins on brand, ICS/IoT depth, historical data and ecosystem integrations but is repeatedly criticised for stale records and paywalled filters; Netlas is strong on DNS/virtual-host-aware HTTP data at low price but scans fewer ports with ~monthly full-internet cycles; LeakIX/ONYPHE/Criminal IP are niche (leaks/misconfig, French CTI, AI risk scoring); GreyNoise is not a scanner index but a sensor network of who is scanning.

### Cited Findings
- Censys scans ~100 most-responsive ports plus ~100 IANA-assigned protocol ports daily, and rescans relevant ports more frequently for weeks after a new CVE; it added IPv6 service support — [Censys SIGCOMM 2025 paper "Censys: A Map of Internet Hosts and Services"](https://zakird.com/papers/censys-2025.pdf); [ACM DL](https://dl.acm.org/doi/pdf/10.1145/3718958.3754344)
- Same paper's coverage table: Censys observes services on 82% of all 65K ports vs Shodan 10% and Netlas 3% (vendor-authored academic paper — potential bias) — [Censys SIGCOMM 2025](https://arianamirian.com/docs/sigcomm_censys2025.pdf)
- Netlas public scanners regularly scan up to 146 ports per IP (141 TCP, 5 UDP); a full internet scan takes about a month; Netlas returns several times more 80/443 records because it accounts for virtual hosts/domain aliases and emphasizes DNS — [Security Vision comparative review part 3](https://www.securityvision.ru/en/blog/sravnitelnyy-obzor-shodan-zoomeye-netlas-censys-fofa-i-criminal-ip-chast-3/)
- Historic survey (~6 yrs old) measured HTTP/80 re-scan intervals: Shodan ~10 days, Censys ~2 days, ZoomEye ~389 days, FOFA ~39 days — [ResearchGate: A Survey on Cyberspace Search Engines](https://www.researchgate.net/publication/348582896_A_Survey_on_Cyberspace_Search_Engines) (outdated)
- Censys claims 92% of its listed services are live vs 68% for Shodan (vendor marketing) — [Censys vs Shodan one-pager (Oct 2025)](https://info.censys.com/hubfs/1-Pagers/Censys-vs-Shodan-One-Pager-251031.pdf); [Censys blog: Poppin' Fresh Data](https://censys.com/blog/the-importance-of-poppin-fresh-data/)
- Academic IoT comparison: Censys had fewer stale entries (esp. certificates); Shodan occasionally reported older configs but broader coverage in some areas — [ResearchGate: Comparative analysis of Shodan and Censys for IoT exposure](https://www.researchgate.net/publication/418419989_Comparative_analysis_of_Shodan_and_Censys_platforms_for_assessing_IoT_exposure)
- Common Shodan complaint: indexed results can be 30-90 days old depending on host; practitioners report lags of days to weeks — [saasswitcher](https://www.saasswitcher.com/blog/shodan-alternatives); [Warbrief 2026](https://warbrief.live/censys-vs-shodan-threat-hunting-comparison-2026/)
- Shodan offers multi-year history; Censys free tier historically limited history (1 week, legacy) — [saasswitcher](https://www.saasswitcher.com/blog/shodan-alternatives)
- Shodan complaint: CVE (`vuln:`) filter paywalled to $359/mo tier, `tag:` to Corporate — [Warbrief 2026](https://warbrief.live/censys-vs-shodan-threat-hunting-comparison-2026/)
- Overall synthesis from comparisons: Censys strongest on port coverage/freshness; Shodan stronger on historical and IoT/ICS; Netlas trades port breadth for DNS/vhost coverage — [Security Vision review](https://www.securityvision.ru/en/blog/sravnitelnyy-obzor-shodan-zoomeye-netlas-censys-fofa-i-criminal-ip-chast-3/); [scansearch.net best Shodan alternatives 2026](https://scansearch.net/en/articles/best-shodan-alternatives/)
- LeakIX focus: exposed services and leaks via plugins (critical/RCE plugins Enterprise-only), with alerting on paid tiers — [LeakIX plans](https://leakix.net/plans); [Gracker](https://gracker.ai/cybersecurity-tools/leakix)
- ONYPHE positioned as French internet scan data + ASM + CTI "views"; ~1 req/sec rate limit — [European Purpose review](https://europeanpurpose.com/tool/onyphe)
- GreyNoise Community: context on internet scanners and "scan-and-exploit" activity (i.e., observes scanners rather than indexing services); Maltego transform available — [GreyNoise Community](https://lb.greynoise.io/plans/community); [Maltego Transform Hub](https://www.maltego.com/transform-hub/greynoise-community-api/)
- Driftnet: API with internet-scan endpoints, saved projects, rate limit ~5 prioritizations/sec over 10-min window; bulk feeds — [Driftnet API docs](https://driftnet.io/api-docs); [internet scans docs](https://driftnet.io/api-docs/internet-scans)
- Modat Magnify: "Device DNA" dataset; product updates through Nov 2025 include autocomplete across search types, expanded SSH search, banner-hash search — [Modat product updates](https://modat.io/product-updates/); [Modat blog intro](https://modat.io/blog/introducing-modat-magnify/)
- Hunt.io: threat-hunting focus (C2 infrastructure, AttackCapture open directories) rather than general asset search — [Hunt.io pricing](https://hunt.io/pricing)

### Inferences
- Freshness and port breadth are the main competitive axes in Western marketing (Censys explicitly attacks Shodan on staleness); a new entrant needs published, verifiable coverage/freshness metrics to be credible.
- Netlas's DNS + vhost-aware HTTP indexing is a differentiator for web-asset (domain-centric) discovery versus IP-centric Shodan.
- [background, unsourced] Query-language notes to verify: Shodan uses `filter:value` syntax (port:, org:, ssl.cert.*, http.favicon.hash:, http.title:, product:, vuln:, has_screenshot:), with screenshots for RDP/VNC/web and favicon mmh3 hashes; Censys Platform uses CenQL (field-based, e.g. host.services.*, web.* entities, with web properties indexed separately from hosts); Netlas uses Lucene-style syntax across Responses/Certificates/DNS/WHOIS indexes; Criminal IP offers AI-based risk scoring, screenshots, favicon search and "Asset Search"/"Domain Search"; LeakIX query syntax with +plugin: filters. Integrations commonly cited: Maltego, Splunk, SpiderFoot, theHarvester, IntelOwl, MISP, Python CLIs/SDKs.

### Gaps
- No vendor-independent 2025-2026 measurement of IPv6 coverage across engines; no IPv6 figures for Netlas, Criminal IP, ONYPHE.
- No G2/Capterra or Reddit review text retrieved this session (searches returned vendor/blog content only); user-complaint evidence rests on blogs.
- Exact port counts for Shodan (often cited ~1,000+ ports) and Criminal IP not verified this session.

## Which do web fingerprinting (app/tech detection) vs pure port/banner data?

### Takeaway
Evidence retrieved is thin: no source directly compares web-technology fingerprinting across engines. Censys and Netlas index HTTP depth (Censys via web properties/certificates; Netlas via DNS/vhost-aware HTTP), Modat adds banner-hash/"Device DNA" fingerprints, while GreyNoise and LeakIX are not general web-tech indexes.

### Cited Findings
- No direct comparison of web technology fingerprinting across Shodan/Censys/Netlas found; closest evidence is Netlas's vhost/domain-alias-aware HTTP records — [Security Vision review](https://www.securityvision.ru/en/blog/sravnitelnyy-obzor-shodan-zoomeye-netlas-censys-fofa-i-criminal-ip-chast-3/)
- Censys data model covers hosts and services with certificate data highlighted as fresher than Shodan's — [ResearchGate IoT comparison](https://www.researchgate.net/publication/418419989_Comparative_analysis_of_Shodan_and_Censys_platforms_for_assessing_IoT_exposure); [Censys SIGCOMM 2025](https://zakird.com/papers/censys-2025.pdf)
- Modat Magnify added banner-hash search and expanded SSH search (device fingerprinting) — [Modat product updates](https://modat.io/product-updates/)

### Inferences
- [background, unsourced] Shodan tags HTTP components (http.component: e.g., WordPress, jQuery) via Wappalyzer-like detection and supports favicon hash; Censys labels software/products with CPEs and vendor/product fields; Netlas includes tag-based tech detection (Wappalyzer-derived); Criminal IP exposes technologies and screenshots. These should be verified in vendor docs before reporting.
- LeakIX, GreyNoise and Driftnet are closer to "finding/event" or "pure service" data than to web-app fingerprinting.

### Gaps
- Could not fetch vendor docs to confirm presence of tech-detection fields, screenshot coverage or favicon-hash support per engine.

## Shutdowns, acquisitions or pivots; company status

### Takeaway
BinaryEdge is dead as a standalone product (shut 31 March 2025, absorbed into Coalition Control). Criminal IP simplified to a single self-serve plan; Censys replaced legacy Search with the credit-based Censys Platform and stopped selling credit packs; new European entrant Modat (founded 2024) launched Magnify in March 2025.

### Cited Findings
- BinaryEdge: all accounts closed 11:59 pm GMT on 31 March 2025; free and paid subscriptions ended; pro-rated refunds; tech incorporated into Coalition Control (AI-powered cyber risk platform) — [Coalition BinaryEdge Transition FAQ](https://www.coalitioninc.com/security/coalition-signals-intelligence)
- Ecosystem fallout: API returns 403; IntelOwl removed its BinaryEdge analyzer; theHarvester and HackTricks flagged it discontinued — [IntelOwl issue #4180](https://github.com/intelowlproject/IntelOwl/issues/4180); [IntelOwl PR #4181](https://github.com/intelowlproject/IntelOwl/pull/4181); [theHarvester issue #1956](https://github.com/laramies/theHarvester/issues/1956); [HackTricks PR #3450](https://github.com/HackTricks-wiki/hacktricks/pull/3450); [OSINT Tool Graveyard 2026](https://maxintel.org/osint-tool-graveyard-2026.html)
- Censys: Starter subscriptions introduced; credit packs discontinued; Platform credit model for Free/Starter — [Censys blog](https://censys.com/blog/introducing-censys-starter-subscriptions/); [Censys docs](https://docs.censys.com/docs/platform-starter-subscriptions)
- Criminal IP: Lite/Medium/Pro unified into Starter $99/mo — [Criminal IP notice](https://www.criminalip.io/knowledge-hub/notice/29346)
- Modat founded 2024, European, launched Magnify 13 March 2025 — [GlobeNewswire](https://www.globenewswire.com/news-release/2025/03/13/3042289/0/en/Modat-launches-premier-product-Modat-Magnify-for-Cybersecurity-Professionals.html); [Hackread](https://hackread.com/modat-launches-premier-product-modat-magnify-for-cybersecurity-professionals/)
- Shodan maintains separate enterprise line (Corporate API, Enterprise Data License) — [Shodan Enterprise](https://enterprise.shodan.io/product-comparison)

### Inferences
- BinaryEdge's exit left a gap in the mid-priced API data market that Netlas, Driftnet, Modat and Criminal IP are positioned to absorb; HackTricks replaced it with other APIs, showing community tooling migrates quickly.
- Censys's pricing moves (Starter tiers, credits) signal a push down-market to compete with Shodan prosumers while keeping ASM as its enterprise revenue core.
- [background, unsourced] Company status to verify: Shodan is a small, privately held company (founder John Matherly); Censys is VC-backed (Ann Arbor, MI; University of Michigan origin); Netlas is a small independent company; Criminal IP is by AI Spera (South Korea); ONYPHE is French; GreyNoise is VC-backed (US); Driftnet is a small UK-based project/company.

### Gaps
- No verified 2025-2026 funding/acquisition news found for Shodan, Netlas, ONYPHE, LeakIX, GreyNoise or Driftnet this session (not searched exhaustively due to tool-call budget).
- Year of Criminal IP plan unification not stated in notice.
- Validin, Hunt.io positioning, and other 2024-2026 entrants not fully profiled.
