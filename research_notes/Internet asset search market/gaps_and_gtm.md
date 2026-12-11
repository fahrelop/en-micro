# Gaps, Segments, Differentiation and GTM for a New Internet Asset Search / EASM Entrant

Research note scope: unmet needs, customer segments, how past entrants won users, operational and legal requirements, and pricing models. Research date 2026-12-11. Limits on method: web fetch was blocked for censys.com, zakird.com and ieeeaccess.ieee.org in this session, so Censys benchmark figures and the 2025 opt-out study come from search-result snippets, not full-text reads. Much of the comparative data is vendor-authored (Censys benchmarking its competitors). Treat it as directional.

## Customer segments, needs and willingness to pay

### Takeaway
Spending divides into three tiers. Individuals (bug bounty hunters, students, researchers) pay $0–$70/month, or a one-time $5 lifetime fee, and grow the community. Practitioners and firms (pentest, red team, SOC, MSSP) pay roughly $250–$1,100/month for API volume and vuln filters. Enterprise and data buyers (cyber insurers, EASM platforms, sales-intelligence, governments/CERTs) buy feeds and contracts. Cyber insurers are a proven, data-hungry buyer: 32 of 34 surveyed insurers use outside-in scan data.

### Cited Findings
**Price anchors (what each segment pays today)**
- Shodan monthly plans: Freelancer $69/mo, Small Business $359/mo, Corporate $1,099/mo — [TrustRadius](https://www.trustradius.com/products/shodan/pricing); [Shodan billing](https://account.shodan.io/billing)
- Third-party listings put Shodan Freelancer at up to 1M results/month and 5,120 scanned IPs/month, and Small Business at 20M results/month and 65,536 IPs/month. These caps are unverified on Shodan's own page — [SoftwareSuggest](https://www.softwaresuggest.com/shodan/pricing)
- Shodan's "vuln" filter requires at least the Small Business plan ($359/mo), so CVE-to-exposure search is a paywalled, higher-tier feature — [Shodan book/FAQ](https://book.shodan.io/getting-started/platform/)
- Shodan uses separate "query credits" (downloads via website, CLI or API) and "scan credits" (on-demand IP scans) — [Shodan help](https://help.shodan.io/the-basics/credit-types-explained)
- Netlas Community plan is free forever, for personal use only: 50 requests/day and up to 200 results per download. Netlas also offers a free Developer license for security software that integrates it — [Netlas pricing](https://netlas.io/pricing/); [Netlas GitHub](https://github.com/netlas-io)
- LeakIX free tier (€0): 25 result pages, 3,000 API requests, a **15-day result delay**. The €25/mo "Bounty Hunter" plan gives 0-day results. Freshness itself is the paywall for bug-bounty buyers — [LeakIX plans](https://leakix.net/plans)
- Censys Free now gets 100 credits/month, which expire monthly, and 1 page of 100 results. Historical host data and extra certificate fields require a paid tier. Solo/Teams plans were replaced by "Starter," and Legacy Search was disabled for Free users — [Censys docs: credits](https://docs.censys.com/docs/platform-credits-free-starter); [Censys transition guide](https://docs.censys.com/docs/transition-guides-for-free-solo-and-teams-subscribers); [Censys changelog Nov 3, 2025](https://docs.censys.com/changelog/november-3-2025)
- Sales-intelligence (tech install base) buyers: BuiltWith is reported at $295 / $495 / $995 per month, and Wappalyzer at Pro $250, Business $450, Enterprise from $850/month. Wappalyzer's free tier is 50 lookups/month. BuiltWith claims about 110k tracked technologies. Prices come from third-party comparison sites, and one claims an unverified ~6x BuiltWith price increase in 2026 — [BuiltWith plans](https://builtwith.com/plans); [Rework comparison 2026](https://resources.rework.com/tools/sales-intelligence/wappalyzer-vs-builtwith); [G2 Wappalyzer](https://g2.com/products/wappalyzer/pricing)

**Cyber insurers**
- Coalition scans from the outside only (domains, subdomains, IPs) and combines that with claims data and threat intel to underwrite — [Guidewire blog](https://www.guidewire.com/resources/blog/technology/the-future-of-cyber-insurance-active-scanning-and-continuous-monitoring-for)
- At-Bay and Guidewire Cyence co-authored a whitepaper that quantifies the loss-ratio benefit of active scanning at underwriting plus continuous monitoring during the policy period — [Guidewire blog](https://www.guidewire.com/resources/blog/technology/the-future-of-cyber-insurance-active-scanning-and-continuous-monitoring-for)
- Gallagher Re CyberIQ: 32 of 34 insurers surveyed use external scanning data, and 23 of 34 use it in underwriting. The major limitation has been uncertainty over whether the data predicts claims. A later study found targeted use can reduce loss ratios — [Gallagher Re outside-in data](https://www.ajg.com/gallagherre/-/media/files/gallagher/gallagherre/gallagher-re-cyberiq-outside-in-data.pdf); [Gallagher Re: can scanning predict claims](https://www.ajg.com/gallagherre/-/media/files/gallagher/gallagherre/cyber-iq-report-can-scanning-technologies-predict-claims.pdf)

**SOC / threat intel**
- GreyNoise built a business on SOC "alert noise" reduction. Its free Community API is rate-limited and omits context, raw data, metadata and tags, which paid plans include — [GreyNoise blog: paid plan benefits](https://greynoise.io/blog/7-benefits-of-a-greynoise-paid-plan); [Dark Reading](https://www.darkreading.com/operations/internet-noise-contributing-to-unnecessary-alert-overload-for-soc-teams)

**Government / CERTs**
- Shadowserver runs attack-surface monitoring and victim-notification services for national CERTs. It presented at APNIC 60 (an Asia-Pacific venue) and at VB2025 on collaborative response to RCEs in exposed edge devices. This is the incumbent model a SEA CERT-facing entrant would meet — [APNIC 60 slides](https://conference.apnic.net/60/assets/presentation-files/a5acd01f-c7e7-4eb0-ba7c-9c4705388a90.pdf); [VB2025 slides](https://www.virusbulletin.com/uploads/pdf/conference/vb2025/slides/Slides-Collaborative-response-to-emerging-critical-RCE-vulnerabilities-in-exposed-edge-devices.pdf)
- Germany's national picture: in Q2 2025, ~791,722 accessible IPs showed exposed metadata. This is a national-level exposure metric of the kind a CERT buyer tracks — [Cyble](https://cyble.com/blog/germany-expanding-threat-landscape-sme-cyber-risks/)

**Overall market**
- ASM market estimates vary with definition: USD 0.9B (2024) growing to 3.3B (2029) per MarketsandMarkets; ~USD 1.9–2.1B in 2025 per other firms; Frost & Sullivan puts the broader "External Risk Mitigation & Management" market at USD 2.69B (2025) growing to 18.2B (2030) — [GlobeNewswire / MarketsandMarkets](https://www.globenewswire.com/news-release/2025/08/21/3137251/0/en/Attack-Surface-Management-Market-Surges-to-3-3-billion-by-2029-Dominated-by-Palo-Alto-Networks-US-IBM-US-Microsoft-US.html); [Frost & Sullivan](https://store.frost.com/external-risk-mitigation-and-management-ermm-solutions-global-2025-2030.html)
- Consolidation: Check Point says that after "more than a dozen acquisitions of ASM vendors," ASM is less often a standalone product. Gartner notes buyers and vendors pushing for consolidation. Deals include CrowdStrike–Reposify and Arctic Wolf–Sevco (Feb 2026) — [Check Point blog](https://blog.checkpoint.com/security/whats-next-for-attack-surface-management-perspectives-from-the-market-leader/); [Gartner abstract](https://www.gartner.com/en/documents/5949739)
- Exposure keeps growing: ReliaQuest reports average exposed ports per organization rose from 103 (H2 2024) to 131 (H1 2025), +27%, and exposed OT ports rose 35% (3.9 to 5.3) — [ReliaQuest](https://reliaquest.com/blog/threat-research-reveals-increase-in-vulnerabilities-external-exposures/)

### Inferences
- Consolidation means standalone EASM point products get absorbed into platforms. A new entrant's most defensible enterprise revenue is probably as a **data supplier**: feeds and APIs to EASM/CTEM vendors, insurers and MSSPs, alongside a self-serve search product for practitioners.
- Insurers are an attractive B2B segment. They already buy outside-in data, need portfolio-scale lookups by domain (not by IP), and value **history** (exposure at bind time vs. at claim time). A web-first, domain-keyed engine with change history fits this better than an IP-first engine.
- Sales-intelligence buyers pay $250–$1,000/month for tech detection. A website-fingerprinting engine produces that data as a by-product, which opens a second, non-security revenue line (the "install base" market). Check whether that is ethically and brand compatible before pursuing it.
- Bug bounty hunters' willingness to pay is low ($5–$69) but they drive word of mouth. LeakIX shows freshness (real-time vs. 15-day delay) works as the key upsell for them.

### Gaps
- No primary data found on Coalition or At-Bay procurement of third-party scan data (build vs. buy) or contract sizes.
- No primary sources found on BSSN/ID-SIRTII or other SEA CERT procurement of exposure data or budgets. No BSSN exposure reports surfaced in English search; Indonesian-language "Lanskap Keamanan Siber" reports should be checked.
- Pentest/red-team firm budgets and MSSP per-tenant pricing for exposure data were not found.
- Academic-segment size (number of papers/researchers using scan data) was not quantified.

## Common complaints and unmet needs with existing engines

### Takeaway
The documented pain points are stale or duplicated data, thin coverage of non-standard ports, IP-only views that miss name-based virtual hosts, paywalled history and vuln filters, and aggressive free-tier rationing (Censys's 2025 shift to 100 credits/month). Independent, non-vendor evidence on complaints is scarce. Most comparative data comes from Censys benchmarking competitors.

### Cited Findings
- Censys (vendor) benchmark, August 2024, against Shodan, FOFA, ZoomEye and Netlas: Censys claims the highest coverage of active services after de-duplication and removal of stale results. It claims ~1/3 of services reported by FOFA and Netlas were non-unique, and that competitors "often report larger totals" inflated by outdated or duplicated data — [Censys blog: Ten Years Later, Evaluating Performance](https://censys.com/blog/evaluating-censys-performance/)
- Censys (vendor) accuracy claims: 730M accurate services (92%) vs. Shodan 550M (68%) vs. FOFA 403M (20%). Honeypot test: Censys found 100% of new services within a week vs. Shodan's average of 57%. Port coverage across all 65k ports: Censys 82% vs. Shodan 10% — [Censys vs Shodan](https://info.censys.com/censys-v-shodan); [Censys: finds new services faster](https://censys.com/the-results-are-clear-censys-finds-new-services-faster-than-shodan/). These are competitor-run benchmarks and not independently verified.
- A 2021 NDSS MADWeb workshop paper measured the freshness of Censys and Shodan results. It is the main peer-reviewed independent freshness study found, and it predates 2024 — [NDSS MADWeb 2021](https://www.ndss-symposium.org/wp-content/uploads/madweb2021_23009_paper.pdf)
- A third-party comparison describes FOFA as partially relying on passive data collection, with slightly weaker breadth of coverage — [DEV Community comparison](https://dev.to/blake_gerry_e54a96df65161/top-5-internet-asset-search-engines-shodan-zoomeye-censys-netlas-and-fofa-165f) (low-authority source)
- Virtual hosts/SNI: Censys says many web servers respond differently depending on the requested hostname, so IP-only scanning is incomplete. That is why it added name-based HTTP/TLS scans and distinguishes "named" from "unnamed" views. Its "Virtual Ghosts" study found hosts still serving content for DNS names that no longer point to them — [Censys blog: Virtual Ghosts](https://censys.com/blog/virtual-ghosts/)
- The SIGCOMM '25 Censys retrospective reports 794M IPv4 services vs. 275M in 2015 (+188%). It says the platform now covers IPv6 and name-based web properties — [Censys 2025 paper (ACM SIGCOMM '25)](https://zakird.com/papers/censys-2025.pdf); [Crossref](https://api.crossref.org/works/10.1145%2F3718958.3754344)
- Paywalls on key features: Censys history and extended certificate fields are paid-only, and Free is limited to 1 page of 100 results. Shodan's vuln filter is Small Business+ only. LeakIX free results are delayed 15 days — [Censys docs](https://docs.censys.com/docs/platform-credits-free-starter); [Shodan book](https://book.shodan.io/getting-started/platform/); [LeakIX plans](https://leakix.net/plans)
- Sales-intel: neither BuiltWith nor Wappalyzer publishes detection-accuracy percentages — [Rework comparison](https://resources.rework.com/tools/sales-intelligence/wappalyzer-vs-builtwith)

### Inferences
- **Web-first is a real differentiator.** The largest incumbent had to retrofit name-based scanning, and IP-first engines (Shodan-style) structurally miss vhost/SNI-only content. An engine that starts from domains (CT logs, passive DNS, crawls), fingerprints each name-based web property, then enriches with L4 port data covers exactly the gap Censys says matters.
- **Publish independent, reproducible accuracy numbers.** Accuracy and duplication are contested, and current benchmarks come from vendors. Shipping per-fingerprint precision/recall and a public freshness dashboard ("median last-seen age") would make transparency a wedge.
- **Free-tier gap.** Censys tightened its free tier in 2025 (credits, 1 results page, Legacy Search disabled for Free). A generous free tier plus free history for researchers could capture displaced users. This is an inference; no documented user backlash was found.
- **CVE-to-exposure speed** sits behind high-tier paywalls at Shodan. A cheap "new CVE, then fingerprint, then affected-host count within N hours" feed is a visible, marketable differentiator, especially through Nuclei-template compatibility (see GTM section).
- **Regional (SEA/Indonesia) coverage** is plausibly under-served (local TLDs like .id, local hosting ASNs, Bahasa-language apps), but no source measured it. It should be measured and published as a launch asset.

### Gaps
- No independent 2024–2026 study of engine freshness/coverage was found. Reddit/HN complaint threads did not surface in search, so complaints about API limits and pricing are inferred from pricing structures, not sourced user voice.
- No data was found on IPv6 coverage across engines, or on SEA/Indonesia regional coverage quality.
- Fingerprint false-positive rates for any engine were not found.

## How past entrants won users

### Takeaway
Every successful entrant used a free or near-free wedge for a technical community before monetizing enterprises. Censys: academic credibility plus free research access (50k free users by 2017). Shodan: recurring $5 lifetime memberships. GreyNoise: a free community API that survives as long as enterprise revenue pays for it. ProjectDiscovery: open-source tools plus a community template repo, then a cloud platform ($25M Series A). LeakIX and Netlas: generous or "free forever" tiers with freshness or volume paywalls.

### Cited Findings
**Censys**
- ZMap was developed at the University of Michigan from 2013. Censys launched in October 2015 as a free research search engine with Google-donated infrastructure. Its grant barred commercial reuse of the data, so it spun out in 2017 when research funding dried up. It had ~50,000 registered free users by 2017 — [UMich tech transfer](https://techtransfer.umich.edu/stories/censys-zmap/); [PortSwigger Daily Swig](https://portswigger.net/daily-swig/censys-how-a-university-project-became-a-major-commercial-security-platform); [Michigan Engineering](https://news.engin.umich.edu/2018/01/internet-scanning-u-m-startup-offers-new-approach-to-cybersecurity/)
- Censys still offers free research access, with increased API limits for approved researchers — [Censys research access docs](https://docs.censys.com/docs/research-access-to-censys-data)

**Shodan**
- Shodan's recurring lifetime-membership promotion: $5 vs. $49 list on Black Friday 2017; $5 in 2018; $1 for the 10-year anniversary (Nov 23, 2019); $4 to celebrate 4M users (2021); $5 in July 2022, July 2023 and August 2025 (24-hour windows). Shodan's blog says it runs a $5 lifetime promo every year — [Slickdeals 2025](https://slickdeals.net/f/18535207-shodan-lifetime-deal-is-back-for-5); [OzBargain 2017](https://ozbargain.com.au/node/343752); [Home Assistant community 2019](https://community.home-assistant.io/t/expired-shodan-lifetime-membership-on-sale-for-1-down-from-49/150158); [Slickdeals $4](https://slickdeals.net/f/14925569-shodan-full-access-lifetime-membership-4); [Shodan blog](https://blog.shodan.io/5-free-things-for-everybody/)
- Shodan had reached 4M users by the 2021 promotion — [Slickdeals](https://slickdeals.net/f/14925569-shodan-full-access-lifetime-membership-4)

**GreyNoise**
- GreyNoise says the free plan "isn't going anywhere." Andrew Morris tied its survival to enterprise revenue ("as long as we continue to add enterprise customers and can afford to pay our staff and AWS bills"). The Community grew to 12,000+ accounts and 1,000+ daily active free users (press release, date unclear). SecurityWeek called free-to-paid conversion "impressive," with ~70 enterprise organizations at the time (older article) — [GreyNoise Community](https://www.greynoise.io/community); [GreyNoise press](https://www.greynoise.io/press/internet-noise-contributing-to-unnecessary-alert-overload-for-soc-teams); [SecurityWeek](https://www.securityweek.com/anti-threat-intelligence-firm-greynoise-scores-investment-cia-backed-q-tel/)
- GreyNoise's Research Community Access (formerly the VIP program) gives free non-commercial premium access to researchers and educators — [GreyNoise docs](https://docs.greynoise.io/docs/vip-program)

**ProjectDiscovery**
- Series A of $25M (Aug 2023, led by CRV), seed $1.7M (SignalFire). At the time: 60k+ GitHub stars, 100k+ weekly downloads, and Nuclei running 50M+ scans/month in 100 countries. The model is to commercialize the OSS stack through a cloud platform. CB Insights (aggregator) lists a $5M convertible note in April 2025 — [ProjectDiscovery announcement](https://projectdiscovery.io/blog/announcing-projectdiscovery-cloud-platform-25-million-series-a-2); [TechCrunch](https://techcrunch.com/2023/08/17/projectdiscovery-raises-25m-to-launch-a-cloud-version-of-its-threat-scanning-platform/); [CB Insights](https://www.cbinsights.com/company/projectdiscovery/financials)
- TechCrunch flagged community reception to commercializing OSS work as an open question — [TechCrunch](https://techcrunch.com/2023/08/17/projectdiscovery-raises-25m-to-launch-a-cloud-version-of-its-threat-scanning-platform/)

**LeakIX / Netlas**
- LeakIX doubles as a reporting platform; volunteer researchers dispatch "hundreds of free reports per month." Its free tier carries a 15-day delay and the €25 Bounty Hunter tier gets 0-day results — [cybersectools](https://cybersectools.com/tools/leakix.md); [LeakIX plans](https://leakix.net/plans)
- Netlas: free-forever Community plan (50 req/day) plus a free Developer license for tools that integrate Netlas, which seeds the ecosystem — [Netlas pricing](https://netlas.io/pricing/)

**Distribution channels**
- Bug bounty platforms publish recon guides featuring Shodan and Censys (Intigriti, Bugcrowd). Recon "search engine" listicles from SOCRadar and Intel 471 are a discovery channel — [Intigriti guide](https://www.intigriti.com/researchers/blog/hacking-tools/complete-guide-to-finding-more-vulnerabilities-with-shodan-and-censys); [Bugcrowd](https://www.bugcrowd.com/blog/shodan-the-search-engine-for-hackers/); [SOCRadar](https://socradar.io/blog/top-10-search-engines-for-pentesters-and-bug-bounty-hunters/)

**Hunter.how**
- No reliable sources found on Hunter.how's growth strategy; searches returned the unrelated email tool Hunter.io.

### Inferences (GTM playbook options, ranked by evidence strength)
1. **Free research and academic access program plus published measurement papers** (Censys, GreyNoise). Partner with Indonesian and SEA universities and publish a "State of SEA Internet Exposure" report. This builds credibility and press.
2. **Integration-led distribution** (ProjectDiscovery, Netlas Developer license). Ship first-class providers for subfinder/uncover-style tools, Nuclei template compatibility (e.g., "run template X against every host fingerprinted as Y"), Maltego, SpiderFoot, and SIEM/SOAR apps. Give OSS tool authors free keys.
3. **Low-cost lifetime or annual hacker tier with event-driven promos** (Shodan). Run a cheap lifetime or annual tier around Black Friday and local events (e.g., Indonesian CTFs, BSides Jakarta). Note Shodan uses it as a recurring, viral event.
4. **Freshness as the paywall** (LeakIX). Free users see results with a delay; paid users get real-time results plus history and alerts.
5. **Community content and reporting** (LeakIX, Shadowserver). Free exposure notifications to SEA CERTs and organizations build goodwill and an opt-in "claim your domain" funnel toward EASM upsell.
6. Keep the free tier sustainably funded by enterprise and data-feed revenue, which is GreyNoise's explicit logic.

### Gaps
- No conversion-rate data (free to paid) for any vendor beyond qualitative claims.
- No data on FOFA's (China) or ZoomEye's user-acquisition tactics in English-language sources.

## Operational and legal requirements of running a scanner

### Takeaway
Industry norms (AWS guidelines, ZMap and Rapid7 practice, academic ethics) require published scanner IP ranges, opt-out URLs in user agents, rate limits, verified-owner opt-outs and up-front coordination with hosting providers, who may still act on automated abuse reports. In the EU, IP addresses can be personal data (CJEU Breyer), so a security legitimate-interest balancing test is needed. In Indonesia, UU ITE Article 30 (illegal access) creates real uncertainty for unauthorized scanning: there is no explicit safe harbour and good intent is no defence. Scanning infrastructure should therefore probably sit outside Indonesia, or be backed by local legal opinion and a BSSN relationship.

### Cited Findings
**Operational norms**
- AWS network-scanning guidelines: no actions that create, modify or delete resources; publish scanning IP ranges; meaningful user-agent strings with an opt-out URL; limit scan rates; provide opt-out for verified owners and honour it within a reasonable period — [AWS Security Blog](https://aws.amazon.com/blogs/security/introducing-guidelines-for-network-scanning)
- Rapid7 (Sonar): IDSs and operators treat port scanning as an attack, so it generates abuse complaints to the hoster/ISP. Notify the hoster beforehand, agree on boundaries, rates and complaint handling, and spread scans across several source IPs — [Rapid7](https://www.rapid7.com/blog/post/2013/09/26/internet-wide-probing-rapid7-sonar/) (2013, still the canonical reference)
- Hyperscaler abuse detection is automated and cannot reliably tell authorized scanning from intrusion. Providers keep discretion to act regardless of legitimacy — [OpenMetal](https://openmetal.io/resources/blog/infrastructure-for-internet-wide-security-scanning-and-attack-surface-management/) (a vendor selling scanning-friendly infrastructure)
- 2025 IEEE Access study "Please Stop Knocking on My Door": ~50% of scanners with identifiable identities lacked effective opt-out, and only seven verified that an opt-out request came from a legitimate administrator — [IEEE Access featured article](https://ieeeaccess.ieee.org/featured-article/please-stop-knocking-on-my-door-an-empirical-study-on-opt-out-of-internet-wide-scanning/); [DOAJ](https://doaj.org/article/a734c1c2101a40c48a357214ca580369)
- Academic norms: public documentation and opt-out rights are standard ethical practice, and documentation can show good faith in litigation — [Georgia Tech / USENIX Security '14 scanning paper](https://faculty.cc.gatech.edu/~mbailey/publications/usesec14_scanning.pdf); [TMA 2017](https://dl.ifip.org/index.html/db/conf/tma/tma2017/tma2017_paper29.pdf)
- SANS ISC has discussed whether internet scanning services are good or bad for defenders (2022), and researcher scanning (May 2025), showing ongoing defender ambivalence — [SANS ISC 2022](https://isc.sans.edu/diary.html?date=2022-10-19); [SANS ISC 2025](https://isc.sans.edu/diary.html?date=2025-05-20)

**GDPR**
- CJEU Breyer (C-582/14): dynamic IP addresses are personal data where the holder can identify the user with third-party information. GDPR Recital 30 names IP addresses as online identifiers. Breyer also recognised a legitimate interest in processing to protect against cyberattacks, subject to balancing — [Hunton](https://www.hunton.com/privacy-and-cybersecurity-law-blog/cjeu-rules-dynamic-ip-addresses-personal-data); [Privacy International](https://privacyinternational.org/explainer/5755/are-ip-addresses-personal-data)
- CJEU M.I.C.M. (C-597/19): a third party's interest can qualify as a legitimate interest under Art. 6(1)(f) — [Thomas Helbing GDPR hub](https://www.thomashelbing.com/en/wissen/dsgvo-hub/rechtsprechung/1.4.34-eugh-m-i-c-m)
- There is academic work on GDPR constraints for processing personal data in botnet/threat detection — [arXiv 2103.01019](https://arxiv.org/pdf/2103.01019)

**Indonesia**
- UU ITE Article 30 (illegal access, UU 11/2008 as amended): para. 1 covers accessing another's system "without right"; para. 3 covers breaching or bypassing security systems. Penalties under Article 46 go up to 8 years and Rp800M, aggravated under Article 52 for government or critical systems — [Hukumonline](https://www.hukumonline.com/klinik/a/bunyi-pasal-30-ayat-1-uu-ite-tentang-peretasan-lt659e7c363776f)
- Indonesian legal commentary: ethical hacking that finds and reports a bug is still unlawful; good intent is not a defence — [Hukumonline: ethical hacker protection](https://www.hukumonline.com/klinik/a/adakah-perlindungan-hukum-bagi-peretas-yang-beretika-i-ethical-hacker-i--lt5e2ac24b89e60/)
- Indonesian university course material classifies port scanning and probing as "cyber-trespass." This is teaching material, not a legal holding — [Esa Unggul LMS](https://lms-paralel.esaunggul.ac.id/mod/resource/view.php?id=33236)
- UU ITE's jurisdictional reach extends to cracking foreign-owned servers, i.e., it has extraterritorial aspects — [Hukumonline: yurisdiksi](https://www.hukumonline.com/klinik/a/jangkauan-yurisdiksi-uu-ite-menjerat-pelaku-icracking-server-i-milik-asing-lt517d0337ad845)

### Inferences
- A compliance package is table stakes and also a marketing asset: published IP ranges, reverse DNS and a landing page on scanner IPs, opt-out with owner verification (where 50% of scanners fail), rate limiting, no exploit payloads, and an abuse SLA. "Ethical scanner" positioning helps with hosting providers, CERTs and insurers.
- Under GDPR, Shodan-style services rely on legitimate interest (security). An EU-facing entrant needs an LIA (legitimate-interest assessment), data minimisation (avoid storing page content with personal data, e.g., banners with emails), retention limits and a data-subject request process. This is an inference from Breyer; no regulator decision on scanning engines was found.
- Indonesia: banner grabbing and fingerprinting of public HTTP responses is arguably not "breaching a security system," but Article 30(1)'s "without right" access is ambiguous. Mitigations: host scanners outside Indonesia (still under UU ITE's extraterritorial reach), get a formal legal opinion, coordinate with BSSN / ID-SIRTII, and never send authentication or exploit attempts. UU PDP (Law 27/2022) likely applies to IPs and banners tied to individuals; this was not researched in depth.
- Hosting: use providers with explicit scanning-friendly policies or own ASN and IP space. Budget for IP churn and abuse-desk staff.

### Gaps
- UU PDP (Law 27/2022) provisions applicable to scan data, and its enforcement status in 2025–2026, were not found.
- No Indonesian court decision or BSSN guidance on internet-wide scanning was found.
- No cost data was found on scanning infrastructure (bandwidth, IP leases, storage per scan cycle). The ZMap ten-year retrospective ([arXiv 2406.15585](https://arxiv.org/html/2406.15585v1)) may contain operational details but was not read in full.
- Abuse-complaint volumes per scanner per month were not found. The IEEE 2025 study and Censys 2025 paper may contain them, but full text was unreachable in this session.
- The current Shodan/Censys/GreyNoise legal basis statements under GDPR were not retrieved.

## Pricing models that work

### Takeaway
The proven stack has four layers. (1) A free tier that is rate-limited, delayed or credit-capped. (2) A cheap individual tier ($5 lifetime at Shodan; €25/mo at LeakIX; ~$69/mo Freelancer). (3) Team and business tiers ($250–$1,100/mo) gated on vuln filters, history, alerts and API volume. (4) Enterprise data feeds and platform contracts. The industry is moving from query counts to credits (Censys 2025), which raises price opacity and is an opening for simple, transparent pricing.

### Cited Findings
- Shodan: one-time membership (list $49, promo $1–$5) plus monthly API tiers of $69 / $359 / $1,099. Query credits and scan credits are separate — [Shodan help](https://help.shodan.io/the-basics/credit-types-explained); [TrustRadius](https://www.trustradius.com/products/shodan/pricing)
- Censys moved to credits: Free 100/month (expiring), Starter, Enterprise. History is paid — [Censys docs](https://docs.censys.com/docs/data-access-tiers-entitlements)
- LeakIX: free (15-day delay) and €25/mo real-time — [LeakIX plans](https://leakix.net/plans)
- Netlas: free-forever personal plan at 50 req/day, plus a free developer license — [Netlas pricing](https://netlas.io/pricing/)
- GreyNoise: free community API (limited fields), paid enterprise, and free research access — [GreyNoise paid plan blog](https://greynoise.io/blog/7-benefits-of-a-greynoise-paid-plan)
- Sales-intel analogues: BuiltWith uses flat plans ($295–$995/mo); Wappalyzer uses metered credits ($250–$850+/mo) — [Rework](https://resources.rework.com/tools/sales-intelligence/wappalyzer-vs-builtwith)
- ProjectDiscovery: free OSS plus a commercial cloud platform — [ProjectDiscovery](https://projectdiscovery.io/blog/announcing-projectdiscovery-cloud-platform-25-million-series-a-2)

### Inferences
- Recommended structure for the entrant:
  - Free tier with generous web-fingerprint queries but delayed freshness and limited history.
  - A low-priced hacker tier (annual, or lifetime promo for launch) with real-time data and CVE-to-exposure queries. This undercuts Shodan's $359 vuln-filter gate.
  - A team tier with alerts, monitors and history diffs.
  - Data-feed and bulk licences for insurers, EASM vendors, MSSPs and sales-intel. Monthly snapshots and change streams are priced per record or per domain.
  - A free tier for CERTs, academia and researchers.
- Local-currency (IDR) pricing and local payment rails (QRIS, e-wallets) are an inferred SEA advantage, since incumbents price in USD/EUR. No source checked whether incumbents support IDR.
- Avoid opaque credit schemes. Censys's credit move creates confusion (third-party pages still quote the old "250 queries/month"), so a clear, simple pricing promise is a differentiator.

### Gaps
- No revenue or ARPU data was found for Shodan, Censys, Netlas, FOFA or LeakIX.
- Enterprise data-feed price points (e.g., Censys/Shodan bulk data licences) are not public.
- No source on whether lifetime deals hurt or help long-term Shodan revenue.
- FOFA's and ZoomEye's pricing tiers were not retrieved.
