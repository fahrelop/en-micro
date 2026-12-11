# Chinese/Asian Cyberspace Search Engines and Web-Technology Fingerprinting Services: Competitor Profiles

Research date: 2026-12-11. **Method caveat:** In this session the vendor pricing pages could not be fetched directly. DNS was blocked for en.fofa.info, zoomeye.ai and hunter.how, and fetching was not attempted for builtwith.com, publicwww.com or wappalyzer.com. Everything below comes from search-engine snippets of vendor pages, third-party reviews, and Chinese community blogs (CSDN, cnblogs). Treat all prices as "last seen" figures and re-verify them on live vendor pages before publishing. Many Chinese-engine figures come from 2019-2024 blog posts and are flagged as possibly outdated.

## Q1: What does FOFA cost today, what are its membership levels, and what are its API limits?

### Takeaway
FOFA (Beijing Huashun Xin'an) sells two parallel price lists. The international site (en.fofa.info) charges in USD: free, about $25/mo, $119/mo, $1,199/mo, and a custom tier. The Chinese site (fofa.info) charges in CNY: 个人版 Personal, 专业版 Professional, 商业版 Business, and 企业版V2 Enterprise. API access is metered by "query credits" and "results per month", rate-limited to 1-5 requests per second, and topped up with F-points (F点). FOFA is cheap at the low end and becomes expensive only for commercial or bulk use.

### Cited Findings
**International (USD) tiers, from a cached en.fofa.info/vip snippet (undated, may be stale)** — [FOFA VIP (EN)](https://en.fofa.info/vip)
- Free (registered, non-commercial): 3k results per month and 300 query credits per month.
- ~$25/mo: 10,000 query credits, up to 100k results per month, 37 Query API fields, 1 request per second.
- $119/mo: 80,000 query credits, up to 800k results per month, 41 fields, 1 request per second, plus the Statistic Aggregation API.
- $1,199/mo: 900,000 query credits, up to 9M results per month, 48 fields (another snippet says 38), 2 requests per second, 5 users, web download, Host API and Statistic Aggregation API.
- Custom tier: 5M query credits and 50M results per month (web and API), 5 requests per second, all fields.
- **Source conflict:** the fofa.so mirror lists different field counts and request rates for the same tiers, including 0 requests per second for the $25 plan — [fofa.so/vip](https://fofa.so/vip). A third-party 2026 comparison confirms the $119 tier (800k results, 1 request per second) and the $1,199 tier — [DEV Community 2026 pricing comparison](https://dev.to/gerry_black/2026-internet-asset-search-pricing-comparison-1nom).

**Chinese (CNY) tiers, from a fofa.info/vip snippet (undated)** — [FOFA VIP (CN)](https://fofa.info/vip)
- 个人版 Personal: ¥199 list, ¥119/month shown. Includes 10,000 queries per month, 100,000 records per month, and the query API.
- 专业版 Professional: ¥999 list, ¥719/month shown. Adds asset category labels (Category) and customer technical support.
- 商业版 Business: ¥9,999 list, ¥7,199/month shown. Includes 900,000 queries per month, 9,000,000 records per month, and commercial-use rights.
- 企业版V2 Enterprise: "/月起" ("from ... per month"), priced through sales.
- F-points: 10,000 F点 = ¥35. One F-point buys query or download data beyond the plan.
- The billing period is ambiguous. The snippet shows both a list price and a "/月" (per month) figure, which may be an annual price expressed per month.
- A third-party tool documents the same account ladder: registered user, Personal, Professional, Business, Enterprise — [fofa_leak_search (GitHub)](https://github.com/anupamme/fofa_leak_search).

**History (outdated, for context only)**
- In 2019, "ordinary member" and "advanced member" accounts got the first 100 or first 10,000 results free per API call per day — [FOFA tutorial 2019](https://redyanly.github.io/2019/08/08/FOFA%E7%AE%80%E4%BB%8B%E5%8F%8A%E4%BD%BF%E7%94%A8%E6%95%99%E7%A8%8B/).
- An older blog says an ordinary member got only 3,000 returned records and 300 queries per month. This matches the current free tier — [CSDN comparison](https://blog.csdn.net/Mr_Yener/article/details/148974239).
- A Hong Kong reseller sells a "FOFA annual membership" — [fofahk.com](https://www.fofahk.com/fofa-membership).

**Operator identity (sources conflict)**
- One source names "BAIMAOHUI" (白帽汇) as FOFA's developer — [cybersecuritynews](https://cybersecuritynews.com/cyber-security-search-engines/).
- Another names Beijing Huashun Xin'an Technology Co. Ltd — [Internet 2.0](https://internet2-0.com/unveiling-chinas-cyber-scanning-capabilities/).
- Both may be correct, since Baimaohui is commonly reported as part of Huashun Xin'an. That link is not verified here.

### Inferences
- FOFA's tiers are roughly 5-10x cheaper per result than Western peers at the low end. The ~$25/mo entry tier undercuts Shodan Freelancer, Censys, and similar products. The steep jump to $1,199/mo is where commercial and data-resale use is gated.
- The two parallel price lists (CNY for domestic, USD for international) suggest FOFA is deliberately pursuing overseas customers, with different field counts per region.

### Gaps
- I could not load the live pricing pages, so I cannot confirm the exact December 2026 prices, whether the CNY figures are monthly or annual, or the current field counts. These must be checked live.
- Enterprise V2 pricing is not public.

## Q2: Why is FOFA popular with bug bounty hunters and red teams, and how do its fingerprint library and icon_hash search work?

### Takeaway
Practitioners favour FOFA for four reasons:
- Very expressive syntax. Supported fields include title, body, header, icon_hash, cert, app=, js_name/js_md5, domain, org, ASN and region, combined with boolean logic.
- A huge product-fingerprint library: 350k+ rules, with 374,023 shown on its library page.
- favicon-hash (icon_hash) pivoting, used to find origin servers behind CDNs/WAFs and to expand a target's asset list.
- Strong coverage of Chinese and Asian assets, at low cost.

### Cited Findings
- FOFA's official help says it has more than 350,000 fingerprint rules in 13 major categories and 150 subcategories. It reports more than 10 billion queryable assets, with about 1 billion added monthly — [FOFA help](https://en.fofa.info/help_articles/list).
- The FOFA rules library page shows 374,023 coverage rules (undated, so likely newer than the 350k figure) — [FOFA library](https://fofa.so/library).
- Older third-party pages cite about 4 billion assets, which is likely outdated — [Slashdot FOFA reviews](https://slashdot.org/software/p/FOFA/).
- On freshness, the official help says the displayed time is the asset's last update. Each new scan overwrites the asset's history, so a timestamp that has not changed for a long time suggests the asset is offline — [FOFA help](https://en.fofa.info/help_articles/list).
  - Implication: FOFA keeps limited per-asset history in the default view, unlike Censys or Shodan history products.
- Bug bounty and red-team community guides promote FOFA "dorking". They describe deeper filters and syntax, and wider coverage "where Shodan snoozes" — [Dork Like a Demon: FOFA Edition (GitHub)](https://github.com/AdityaBhatt3010/Dork-Like-a-Demon-FOFA-Edition-for-Hackers-Bug-Bounty-Hunters); [OSINT Team blog](https://osintteam.blog/dork-like-a-demon-fofa-edition-for-hackers-bug-bounty-hunters-a81f154d51d5?gi=a72e96c4107d).
- A fingerprinting methodology post calls favicon hash "king", "the most reliable single-operator fingerprint", across FOFA, Shodan, ZoomEye, Censys, MODAT and Hunter.how — [wolfsec1337 Medium](https://wolfsec1337.medium.com/finding-unique-fingerprint-keywords-for-fofa-shodan-zoomeye-censys-modat-hunter-how-5198993c1bca).
- Origin-IP discovery is a common use. Companies reuse a favicon across their infrastructure, so a non-CDN IP serving the target's favicon hash is likely the origin server — [Full Bug Bounty Methodology 2026 (GitHub)](https://github.com/Cyber-note/Full-Bug-Bounty-Hunting-Methodology-2026).
- Tools that generate icon_hash queries for multiple engines include favinfo (Shodan, FOFA, Censys, ZoomEye, Quake) and FavHash — [favinfo](https://github.com/rix4uni/favinfo); [FavHash](https://github.com/giriaryan694-a11y/FavHash).
- FOFA maintains an official "Awesome-FOFA" repository of asset-expansion playbooks, including APT infrastructure tracking such as Sidewinder — [Awesome-FOFA](https://github.com/FofaInfo/Awesome-FOFA/blob/main/Basic%20scenario/Practical%20FOFA%20Asset%20Expansion-%20Sidewinder%20APT.md).
- A Chinese blogger's comparison table rates FOFA's syntax richness "极高" (very high) versus Hunter's "中高" (medium-high). It rates FOFA's coverage of domestic Chinese assets very high — [CSDN comparison](https://blog.csdn.net/Chengbei11/article/details/160474161); [CSDN 5-tool comparison](https://blog.csdn.net/eee77/article/details/155130794).
- FOFA is also used offensively. Vectra describes attacker use of Shodan and FOFA — [Vectra](https://www.vectra.ai/blog/how-attackers-use-shodan-fofa).
  - Internet 2.0 ties APT41 to FOFA use for passive reconnaissance. The article is about 2.4 years old — [Internet 2.0](https://internet2-0.com/unveiling-chinas-cyber-scanning-capabilities/).
  - A weaker Substack source claims at least 13 APT groups use FOFA. This is unverified — [Substack QUICKLOOK](https://bobbragg.substack.com/p/quicklook-chinas-silent-weapon-for).

### Inferences
- FOFA's moat is its fingerprint library (app="..." rules) together with expressive field search and low price. Combined with how easily icon_hash pivots, this makes it a favourite for fast exposure hunting after new CVEs. Chinese researchers routinely publish FOFA dorks with PoCs.
- Overwriting history is a weakness for threat-intel and forensic users who need time series.

### Gaps
- There is no independent accuracy benchmark for FOFA's rules (false-positive rates).
- No official FOFA user count was found.

## Q3: How do ZoomEye, 360 Quake, Qianxin Hunter, Hunter.how and DayDayMap compare on pricing, features, coverage and data trust?

### Takeaway
Each engine has a distinct niche:
- **ZoomEye (Knownsec):** Western-facing (zoomeye.ai), points-based, sells lifetime deals. Its reputation was badly damaged by the November 2025 Knownsec leak.
- **360 Quake:** strongest at protocol depth and vulnerability association. Cheap annual memberships.
- **Qianxin Hunter (鹰图):** strongest on Chinese government/enterprise web assets. Generous daily free points.
- **Hunter.how:** lightweight, free daily quota plus monthly subscriptions. Very little public data.
- **DayDayMap (Webray / 盛邦安全):** the newest. Pitched on IPv6 scale and natural-language (LLM) search.

Record counts are not comparable across engines because their storage units differ (ip:port vs host:port vs ip:port:date).

### Cited Findings
**ZoomEye (Knownsec 知道创宇)**
- Pricing page (zoomeye.ai/pricing, garbled snippet): tiers from 5 to 5,000 results per day plus a custom tier. API use is charged in ZoomEye-Points, where 1 point = 1 result. Per-second rate limits rise by tier. Some features cost extra points, such as honeypot filtering and vulnerability association — [ZoomEye pricing](https://www.zoomeye.ai/pricing).
- Black Friday lifetime deals:
  - Membership $149 and Membership Pro $999, one-time payment — [ZoomEye X](https://x.com/zoomeye_team/status/2126993822504927740).
  - Bonus points of 1M or 800k for Membership, and 5M or 4.8M for Pro (existing vs new users), valid for 1 year — [ZoomEye X](https://x.com/zoomeye_team/status/1994303107572887627).
  - Pro adds vul.cve search and "BugBounty Radar" — [ZoomEye X](https://x.com/zoomeye_team/status/1995508939421524043).
  - **Date flag:** some posts' timestamps suggest the promotion ran again in late 2026, so it may recur yearly.
- The official Python SDK moved to the ZoomEye v2 API in v3.0.0 (2025-02-06). It authenticates by API key only — [ZoomEye-python](https://github.com/knownsec/ZoomEye-python); [404StarLink](https://github.com/knownsec/404StarLink/blob/master/detail/ZoomEye-Python.md).
- Knownsec announced route optimisation for global users as part of a rebrand toward international markets — [ZoomEye X](https://x.com/zoomeye_team/status/1772156522245890055).
- ZoomEye uses dual engines: Xmap for device probing and Wmap for web probing — [CSDN](https://blog.csdn.net/Mr_Yener/article/details/148974239). Internet 2.0 describes an ICS focus — [Internet 2.0](https://internet2-0.com/unveiling-chinas-cyber-scanning-capabilities/).
- **Knownsec leak (November 2025):**
  - About 12,000 documents allegedly leaked, including exploit tooling and target lists naming Japan, Vietnam and India — [TMCnet](https://blog.tmcnet.com/blog/rich-tehrani/security/leak-at-knownsec-alleged-exposure-of-offensive-cyber-tools-and-target-lists.html).
  - A spreadsheet lists 80 entities that Knownsec allegedly collected data from — [Risky Business](https://risky.biz/risky-bulletin-another-chinese-security-firm-has-its-data-leaked/).
  - Prioritized countries reportedly included Taiwan, the US, Japan, India, Korea, Vietnam and Singapore — [Resecurity](https://www.resecurity.com/blog/article/knownsec-data-breach-a-trove-of-espionage-tradecraft-with-an-insider-narrative).
  - Analysts report that ZoomEye data fed live target lists — [DomainTools](https://dti.domaintools.com/research/the-knownsec-leak-yet-another-leak-of-chinas-contractor-driven-cyber-espionage-ecosystem); [Botcrawl GhostX](https://botcrawl.com/ghostx-framework-leak-exposes-chinas-offensive-cyber-tools-and-data-collection-systems/).
  - Cybernews reports 95 GB of Indian immigration records, 3 TB of LG U+ call logs, and 459 GB of Taiwanese transport data — [Cybernews](https://cybernews.com/security/knownsec-leak-exposes-involvement-in-state-linked-cyber-operations/).
  - **Caveat:** public verification is incomplete. Risky Business calls the leak "rather benign" compared with the i-SOON leak.
- An OSINT reviewer warns that ZoomEye queries are logged (an OPSEC risk) and that the data may be accessible to the Chinese government. This is the reviewer's opinion — [osintbench](https://osintbench.com/tools/zoomeye/).

**360 Quake (360 / Qihoo)**
- Advanced membership pricing (2023 blog): ¥499/yr list, ¥299/yr promo. Lifetime membership ¥1,999 list, ¥999 promo — [cnblogs 2023](https://www.cnblogs.com/viphhs/p/17812259.html).
- Older promotions offered advanced membership at ¥99/yr — [Anquanke 2021](https://www.anquanke.com/post/id/237527); [Chaitin Rivers](https://rivers.chaitin.cn/blog/cq94n1h0lnechd243peg).
- Monthly credits reset by tier to 3,000, 5,000 or 10,000. Purchased long-term credits never expire — [cnblogs](https://www.cnblogs.com/viphhs/p/17812259.html).
- The free API gives about 3,000 credits per month, 5 free queries, and at most 400 records per query. **Possibly outdated** — [CSDN](https://blog.csdn.net/leah126/article/details/140007407).
- The API uses an X-QuakeToken header against the v3 search endpoint — [GitHub 360Quake](https://github.com/test502git/360Quake/blob/main/360-QUAKE.py).
- Quake stores records as ip:port:date, so it keeps history per scan date. FOFA and ZoomEye store host:port, and Shodan stores ip:port — [CSDN comparison](https://blog.csdn.net/weixin_39560112/article/details/131394590).
- Bloggers rate Quake as very deep at protocol parsing and "极强" (very strong) at vulnerability association — [CSDN](https://blog.csdn.net/Mr_Yener/article/details/148974239).

**Qianxin Hunter (奇安信鹰图, hunter.qianxin.com)**
- Free points (older blogs, figures conflict): one says 500 points per day; another says 2,000 points per day, with 10 points per 10-record page and no charge for violation-filtered data.
- Top-up packs: ¥10 ≈ 3,030 queries; ¥100 ≈ 30,600; ¥1,000 ≈ 309,000; ¥10,000 ≈ 3.12M. **Possibly outdated** — [CSDN](https://blog.csdn.net/m0_37856131/article/details/123152538); [NoMoney](https://github.com/H-Limbus/NoMoney).
- The API endpoint is openApi/search, with up to 100 results per page and a filter for web vs non-web assets — [HunterApi](https://github.com/akkuman/HunterApi); [hunter_api](https://github.com/GoJiPo/hunter_api).
- Vendor-reported figures: 300M unique IPs and more than 2B deduplicated assets, full-port coverage. Chinese web assets refresh in 4-7 days — [CSDN](https://blog.csdn.net/Mr_Yener/article/details/148974239).
- Bloggers call the UI friendly, with high recognition of Chinese government and enterprise web assets. Non-members cannot use "hot" syntax. Favicon search and batch search are supported — [CSDN](https://blog.csdn.net/Mr_Yener/article/details/148974239).

**Hunter.how**
- Offers a free search quota per account per day plus monthly subscriptions. Details are at hunter.how/pricing (not retrievable). The support repository's changelog was last updated in August 2023 (v1.7) — [Hunter-How Support](https://github.com/Hunter-How/Support).
- It appears in fingerprinting methodology guides alongside FOFA, Shodan and others — [wolfsec1337](https://wolfsec1337.medium.com/finding-unique-fingerprint-keywords-for-fofa-shodan-zoomeye-censys-modat-hunter-how-5198993c1bca).

**DayDayMap (盛邦安全 / Webray)**
- Launched in May 2024 as an academia-industry platform, co-developed with Tsinghua University — [China Securities Journal](https://www.cs.com.cn/ssgs/gsxw/202405/t20240517_6410525.html); [FreeBuf](https://www.freebuf.com/company-information/408224.html).
- The homepage shows about 4.9B IPv6 assets; a media report says about 3.9B (different dates) — [daydaymap.com](https://www.daydaymap.com/).
- It added hot-topic fingerprints such as LLM services, electronic screens and iDirect satellite devices, plus an AI semantic engine for natural-language search — [Zhihu](https://zhuanlan.zhihu.com/p/1900186205569646857).
- Named a WIT2024 Top 10 security technology innovation — [FreeBuf](https://www.freebuf.com/company-information/415346.html).
- A June 2026 article frames it as a "global cyberspace situation platform" with strategic value — [China.com](https://tech.china.com/articles/20260616/202606161895141.html).

**Cross-engine notes**
- In one Chinese blogger's comparison, advanced members of FOFA, DayDayMap, Quake and Hunter can each pull up to 10,000 results per query — [CSDN](https://blog.csdn.net/Chengbei11/article/details/160474161).
- Record counts are not comparable. The storage units differ, and a widely shared chart confused rule counts with record counts — [CSDN](https://blog.csdn.net/weixin_39560112/article/details/131394590).
- An NDSS 2025 / arXiv study found that 67% of ZoomEye's and 72% of FOFA's scanning IPs are in China, and that FOFA rotates its scanner IPs about every 3 months.
  - Rotating scanner IPs makes FOFA's scanners harder to block or identify.
  - On ZooKeeper results, FOFA masks all client IPs, while ZoomEye masks only its own.
  - Hunter (2021) is listed as a China-based engine.
  - [arXiv 2412.15696](https://arxiv.org/html/2412.15696v1); [NDSS paper](https://www.ndss-symposium.org/wp-content/uploads/2025-1924-paper.pdf).
- Flashpoint lists 360 Quake among China's "walled garden" asset-mapping tools — [Flashpoint](https://flashpoint.io/blog/chinas-walled-garden-redefining-cyber-threat-landscape/).
- Chinese multi-engine aggregators (FOFA, ZoomEye, Censys, Hunter, Quake) are widespread — [CSDN](https://blog.csdn.net/leah126/article/details/140007407). Users combine engines because each has gaps.

### Inferences
- The Chinese market is commoditised on price (¥99-¥499/yr advanced memberships, free daily points). Vendors compete on fingerprint libraries and domestic coverage. Their main buyers are Chinese government and enterprise customers and the HVV (护网) red/blue-team exercise ecosystem.
- Points/credit models (1 point = 1 result) are the norm. Lifetime deals (ZoomEye, Quake) are common and signal aggressive user acquisition.
- After the Knownsec leak, Western enterprise buyers face a real reputational and compliance barrier to using ZoomEye. Similar concerns probably extend to other PRC engines, which is an opening for trusted non-PRC providers.

### Gaps
- Current (2026) Quake, Hunter, Hunter.how and DayDayMap pricing and point rules were not found from official sources.
- No official user counts were found for any engine.
- Fingerprint rule counts for ZoomEye, Quake, Hunter and DayDayMap were not found.

## Q4: How do BuiltWith, Wappalyzer, PublicWWW and WhatRuns make money from web-technology fingerprinting?

### Takeaway
These products monetise "technographics" for sales and marketing lead generation: lists of sites using technology X, enriched with contacts and traffic. Free single-site lookups via browser extensions serve as the funnel. Revenue comes from paid list exports, credits and APIs. Price points are roughly $250-$1,000/month. They serve a different buyer (sales/RevOps) than the security engines, even though the fingerprinting technique overlaps.

### Cited Findings
**BuiltWith**
- Pricing per third-party reviews (2026): Basic $295/mo, Pro $495/mo, Team $995/mo. Annual billing costs about 10x the monthly price.
- Plan limits: Basic covers 2 technologies, 2 keywords and 1 login. Pro has unlimited technologies. Team adds unlimited logins and reportedly 1.2M API credits.
- Single lookups are free; lists, reports and exports require a paid plan. There is no trial.
- One source cites a "Team Ultra" tier at $6,000/mo (single source).
- The knowledge base and pricing page disagree on Team ($950 vs $995).
- Sources: [LeadOcean](https://leadocean.io/blog/builtwith-pricing); [Nubela review](https://nubela.co/blog/builtwith-review/); [ColdIQ](https://coldiq.com/tools/builtwith); [Derrick](https://derrick-app.com/tools/builtwith-pricing).
- Coverage claims: 491.9M domains, 127,890 technologies tracked, history going back many years (vendor claims via a third party). Revenue estimates range from ~$14M to ~$18M ARR; these are third-party estimates, and the 14M figure comes from an older post — [MarketIntelligenceTools](https://marketintelligencetools.com/reviews/builtwith/); [BoringCashCow](https://boringcashcow.com/post/single-person-software-businesses-that-make-millions).

**Wappalyzer**
- Pricing (sources conflict):
  - Newer structure (2026 reviews): Pro ~$250/mo; Business ~$450/mo with 20,000 API credits; Enterprise $850+/mo with 200,000+ credits. API access starts at Business. A lookup costs 1 credit, or 5 credits for a live recursive lookup. The free tier gives about 50 lookups per month — [ColdIQ](https://coldiq.com/tools/wappalyzer); [DomScan](https://domscan.net/pricing/wappalyzer).
  - Older structure: Starter $149 (5k credits), Team $249 (50k), Business $449 (200k), Enterprise $849 — [Insider Apps](https://insiderapps.com/app/wappalyzer); [Crozdesk](https://crozdesk.com/software/wappalyzer/pricing).
- Company: based in Melbourne with 1-10 employees — [Crunchbase](https://www.crunchbase.com/organization/wappalyzer). A third-party guide estimates revenue at about $18M — [ZoomInfo pipeline](https://pipeline.zoominfo.com/sales/wappalyzer-alternatives). This estimate is unreliable.
- Closed-sourced in 2023. The GitHub repository went private (August 2023 per most sources; one says May 2023) and the npm package (7.0.3) is deprecated — [HN thread](https://news.ycombinator.com/item?id=37236746); [dochne/wappalyzer](https://github.com/dochne/wappalyzer); [DEV](https://dev.to/rimulabs/the-wappalyzer-npm-package-is-deprecated-options-for-detecting-tech-stacks-in-code-3coi).
- The community continues the fingerprints as enthec/webappanalyzer (GPL-3.0), which tools such as ProjectDiscovery's wappalyzergo and webanalyze now load — [Next Gen Nexus](https://thenextgennexus.com/2026/05/14/wappalyzer-paywalled-itself-in-2023-heres-the-oss-powered-replacement/); [Lissy93 fork](https://github.com/Lissy93/wapalyzer).

**PublicWWW (source-code search)**
- Pricing (third-party sources, inconsistent): Pro $109/mo or $1,090/yr, with day or week passes of $49/$79; Business $199/mo; Enterprise $499/mo. Other sources quote $29-$249.
- Maximum rows per search: Free 1,000; Pro 100k; Business 300k; Enterprise 1M. The free tier is limited to the top ~3M sites. Paid plans include an API. The index covers hundreds of millions of pages (one source says 1B+).
- Sources: [inite.ai](https://inite.ai/en/atlas/publicwww.com); [iTechGuides](https://www.itechguides.com/best/technographic-data-software/publicwww/); [ColdIQ](https://coldiq.com/tools/publicwww); [Toolsurf](https://www.toolsurf.com/publicwww-2026-complete-review-pricing-access-2026-plans-features-best-deals-compared/).
- Unique feature: full-text search of HTML, JS and CSS source. Use cases include finding sites by tracking IDs, snippets or JS libraries. This overlaps with FOFA's body= and js_ searches.

**WhatRuns**
- A free browser extension with no account required, used for single-site lookups rather than lists — [MarketIntelligenceTools](https://marketintelligencetools.com/reviews/builtwith/).

**Market framing**
- Sales teams use BuiltWith for technology-install lists. Wappalyzer and WhatRuns are mostly used for one-off lookups — [MarketIntelligenceTools](https://marketintelligencetools.com/reviews/builtwith/).
- A wider technographics market exists (HG Insights, ZoomInfo, PredictLeads, and others) — [PredictLeads](https://predictleads.com/blog/best-wappalyzer-alternatives/); [Rework](https://resources.rework.com/tools/sales-intelligence/best-technographic-data-providers-2026).

### Inferences
- Web-technology fingerprinting companies get about 10-50x more revenue per data point than the security engines, because they sell to sales budgets. A security engine with a rich app= fingerprint library (like FOFA's 374k rules) could in principle enter technographics, but would need firmographic and contact enrichment, which FOFA does not offer.
- Wappalyzer's 2023 closed-sourcing pushed the open-source security community toward community forks. That created a shared open fingerprint baseline that any new entrant can use.

### Gaps
- No primary-source revenue data exists; all figures are third-party estimates.
- No official 2026 pricing pages were retrieved.
- No information was found on WhatRuns' business model or ownership beyond "free".

## Q5: What gaps do these engines leave, and what legal or geopolitical constraints apply?

### Takeaway
Gaps include:
- Trust and geopolitics for PRC engines: data-access exposure under Chinese law, OPSEC logging of queries, and the Knownsec leak.
- English-language UX and support quality.
- Limited history (FOFA overwrites history).
- Inconsistent and opaque pricing.
- Region skew: strong in China, weaker elsewhere by reputation.
- Web-tech tools lack security context, and security engines lack firmographics.

### Cited Findings
- China's Data Security Law (effective September 2021) sets penalties including rectification orders, warnings, fines and forfeiture. It governs data processing and export — [DigiChina translation](https://digichina.stanford.edu/work/translation-data-security-law-of-the-peoples-republic-of-china/); [JDSupra](https://www.jdsupra.com/post/fileServer.aspx?fName=03e57c31-910c-47d2-ba20-f4ea633de232.pdf).
- A Forbes commentary from March 2026 says China's amended Cybersecurity Law is stricter and that overseas activity China deems harmful could trigger sanctions or asset freezes. This is an analyst's reading — [Forbes](https://www.forbes.com/sites/jillgoldenziel/2026/03/02/chinas-cybersecurity-law-just-got-tougher-the-us-is-fighting-back/).
- Query logging and possible state access are OPSEC concerns for ZoomEye users. This is a reviewer's opinion — [osintbench](https://osintbench.com/tools/zoomeye/).
- Leaked i-SOON documents describe "network investigation and reconnaissance" as a public-security function. Internet 2.0 ties FOFA to APT41 reconnaissance — [Internet 2.0](https://internet2-0.com/unveiling-chinas-cyber-scanning-capabilities/).
- The Knownsec leak (see Q3) alleges that ZoomEye data fed state-linked target lists — [DomainTools](https://dti.domaintools.com/research/the-knownsec-leak-yet-another-leak-of-chinas-contractor-driven-cyber-espionage-ecosystem).
- Scanner infrastructure is mostly China-based (67-72% of IPs), and FOFA rotates its scanner IPs — [arXiv](https://arxiv.org/html/2412.15696v1).
  - Rotation makes FOFA's scanning harder to attribute. Some defenders block known scanner IPs, and rotation also undermines the ethical-scanning norms the paper discusses.
- FOFA overwrites asset history on each rescan — [FOFA help](https://en.fofa.info/help_articles/list).
- Pricing opacity is widespread. FOFA's CN and EN pages and its mirror disagree on API fields and request rates, and Chinese engines' point rules change often (see Q1 and Q3).
- There are no sanctions on FOFA, ZoomEye, Quake or Hunter: no source documented US or EU sanctions or Entity List designations for any of these engines.
  - Qihoo 360 has been on the US Entity List since 2020. That is my own background knowledge and was **not verified in this session** — re-check it before stating it.

### Inferences
- A Western- or neutral-jurisdiction competitor can win regulated buyers who cannot justify sending queries (which reveal their targets) to PRC-hosted services: finance, government, defence and critical infrastructure. It can do this while matching FOFA-style syntax: icon_hash, body, title, cert, app fingerprints and js hashes.
- Open differentiators include:
  - transparent USD pricing
  - English-first documentation and support
  - retained per-asset history and time series
  - verifiable scan ethics (static, documented scanner IPs and opt-out)
  - an openly published fingerprint library, building on webappanalyzer
  - combining security and technographic data (fingerprint plus firmographic) to serve both SecOps and sales/RevOps buyers.
- Bug bounty hunters will likely keep using FOFA because it is cheap and its syntax is rich. Price-matching at the low end (~$25/mo) may be needed to win that segment.

### Gaps
- Whether Chinese engines restrict access from certain countries, or whether overseas accounts get different data, was not found. It is not documented in the sources retrieved.
- Applicability of PRC data-export rules (2022 CAC cross-border measures) specifically to scan data was not found.
- The US Entity List status of Qihoo 360 and Knownsec in 2026 was not verified in this session.
- Live vendor pages (en.fofa.info, zoomeye.ai, hunter.how) were blocked by this session's network allowlist and should be verified separately.
