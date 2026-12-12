package cms

import "regexp"

// Fingerprint table. Each rule is written from how the CMS itself builds pages
// (its default generator tag, headers, cookies and file layout). Matches are
// case-insensitive. A new rule needs a fixture in testdata/ that verifies it
// and, where the rule uses a weak signal, a look-alike fixture that must not.

func gen(match string, version string) signal {
	s := signal{kind: kGenerator, match: match, strong: true}
	if version != "" {
		s.version = regexp.MustCompile(version)
	}
	return s
}
func header(key, match string) signal {
	return signal{kind: kHeader, key: key, match: match, strong: true}
}
func headerV(key, match, version string) signal {
	s := header(key, match)
	s.version = regexp.MustCompile(version)
	return s
}
func cookie(prefix string) signal { return signal{kind: kCookie, match: prefix, strong: true} }
func path(match string) signal    { return signal{kind: kPath, match: match} } // weak
func pathStrong(match string) signal {
	return signal{kind: kPath, match: match, strong: true}
}
func pathRe(match, re string) signal {
	return signal{kind: kPath, match: match, re: regexp.MustCompile(re), strong: true}
}
func host(match string) signal { return signal{kind: kHost, match: match, strong: true} }
func hostWeak(match string) signal {
	return signal{kind: kHost, match: match}
}
func attr(tag, name, valuePrefix string) signal {
	return signal{kind: kAttr, key: tag, attr: name, match: valuePrefix, strong: true}
}

var rules = []Rule{
	// ---- self-hosted CMS ----
	{Slug: "joomla", Name: "Joomla", signals: []signal{
		gen("joomla!", `(?i)^joomla!\s+(\d+\.\d+(?:\.\d+)?)`),
		header("X-Content-Encoded-By", "joomla"),
		attr("script", "class", "joomla-script-options"),
		pathStrong("/media/vendor/joomla-custom-elements/"),
		path("/media/system/js/"),
		path("/media/jui/"),
		path("/media/templates/site/"),
		path("/components/com_"),
	}},
	{Slug: "drupal", Name: "Drupal", signals: []signal{
		gen("drupal ", `(?i)^drupal\s+(\d+)`),
		headerV("X-Generator", "drupal", `(?i)drupal\s+(\d+)`),
		header("X-Drupal-Cache", ""),
		header("X-Drupal-Dynamic-Cache", ""),
		attr("script", "data-drupal-selector", ""),
		pathStrong("/core/misc/drupal.js"),
		pathStrong("/misc/drupal.js"),
		path("/sites/default/files/"),
		path("/sites/all/themes/"),
		path("/sites/all/modules/"),
		path("/core/themes/"),
		path("/core/modules/"),
	}},
	{Slug: "typo3", Name: "TYPO3", signals: []signal{
		gen("typo3", `(?i)^typo3\s+(\d+\.\d+)`),
		path("/typo3conf/"),
		path("/typo3temp/"),
	}},
	{Slug: "magento", Name: "Magento (Adobe Commerce)", signals: []signal{
		header("X-Magento-Cache-Debug", ""),
		header("X-Magento-Tags", ""),
		cookie("x-magento-vary"),
		attr("script", "type", "text/x-magento-init"),
		pathStrong("/static/frontend/"),
		pathRe("/static/version", `/static/version\d+/frontend/`),
		pathStrong("/skin/frontend/"),
		pathStrong("/js/mage/"),
		pathStrong("/js/varien/"),
		path("/static/version"),
	}},
	{Slug: "prestashop", Name: "PrestaShop", signals: []signal{
		gen("prestashop", ""),
		header("Powered-By", "prestashop"),
		cookie("prestashop-"),
		path("/modules/ps_"),
		path("/themes/classic/assets/"),
	}},
	{Slug: "opencart", Name: "OpenCart", signals: []signal{
		cookie("ocsessid"),
		pathStrong("/catalog/view/theme/"),
		pathStrong("/catalog/view/javascript/"),
	}},
	{Slug: "ghost", Name: "Ghost", signals: []signal{
		gen("ghost ", `(?i)^ghost\s+(\d+\.\d+(?:\.\d+)?)`),
		attr("script", "data-ghost", ""),
		path("/content/images/"),
		path("/assets/built/"),
	}},
	{Slug: "bitrix", Name: "1C-Bitrix", signals: []signal{
		header("X-Powered-CMS", "bitrix"),
		cookie("bitrix_sm_"),
		pathStrong("/bitrix/js/"),
		pathStrong("/bitrix/templates/"),
		pathStrong("/bitrix/cache/"),
	}},
	{Slug: "dnn", Name: "DNN (DotNetNuke)", signals: []signal{
		cookie(".dotnetnuke"),
		cookie("dnn_ismobile"),
		pathStrong("/portals/_default/"),
		path("/desktopmodules/"),
		path("/portals/0/"),
	}},
	{Slug: "umbraco", Name: "Umbraco", signals: []signal{
		headerV("X-Umbraco-Version", "", `^(\d+(?:\.\d+)*)`),
		path("/umbraco/"),
		path("/app_plugins/"),
	}},
	{Slug: "concrete", Name: "Concrete CMS", signals: []signal{
		gen("concrete5", `(?i)^concrete5\s*-\s*(\d+(?:\.\d+)*)`),
		gen("concrete cms", `(?i)^concrete cms\s*-?\s*(\d+(?:\.\d+)*)`),
		path("/concrete/js/"),
		path("/concrete/css/"),
		path("/application/files/"),
	}},
	{Slug: "craft", Name: "Craft CMS", signals: []signal{
		header("X-Powered-By", "craft cms"),
		cookie("craftsessionid"),
		pathStrong("/cpresources/"),
	}},
	{Slug: "aem", Name: "Adobe Experience Manager", signals: []signal{
		pathStrong("/etc.clientlibs/"),
		path("/etc/designs/"),
		path("/content/dam/"),
	}},
	{Slug: "sitecore", Name: "Sitecore", signals: []signal{
		cookie("sc_analytics_global_cookie"),
		path("/-/media/"),
		path("/sitecore/"),
	}},
	{Slug: "hubspot", Name: "HubSpot CMS", signals: []signal{
		gen("hubspot", ""),
		pathStrong("/hs/hsstatic/"),
		pathStrong("/_hcms/"),
		path("/hubfs/"),
		hostWeak("hsappstatic.net"),
	}},
	{Slug: "moodle", Name: "Moodle", signals: []signal{
		cookie("moodlesession"),
		pathStrong("/theme/yui_combo.php"),
		pathStrong("/lib/javascript.php"),
		pathStrong("/theme/styles.php"),
	}},
	{Slug: "ojs", Name: "Open Journal Systems", signals: []signal{
		gen("open journal systems", `(?i)^open journal systems\s+(\d+(?:\.\d+){1,3})`),
		cookie("ojssid"),
		path("/lib/pkp/"),
		path("/plugins/themes/"),
	}},

	// ---- hosted builders and shops ----
	{Slug: "shopify", Name: "Shopify", signals: []signal{
		header("X-ShopId", ""),
		header("X-Shopify-Stage", ""),
		header("Powered-By", "shopify"),
		cookie("_shopify_"),
		attr("meta", "name", "shopify-"),
		host("cdn.shopify.com"),
		pathStrong("/cdn/shopifycloud/"),
		path("/cdn/shop/"),
	}},
	{Slug: "wix", Name: "Wix", signals: []signal{
		gen("wix.com", ""),
		header("X-Wix-Request-Id", ""),
		host("static.parastorage.com"),
		host("static.wixstatic.com"),
	}},
	{Slug: "squarespace", Name: "Squarespace", signals: []signal{
		header("Server", "squarespace"),
		host("static1.squarespace.com"),
		host("assets.squarespace.com"),
	}},
	{Slug: "webflow", Name: "Webflow", signals: []signal{
		gen("webflow", ""),
		attr("html", "data-wf-site", ""),
		attr("html", "data-wf-page", ""),
		host("website-files.com"),
		host("uploads-ssl.webflow.com"),
	}},
	{Slug: "weebly", Name: "Weebly", signals: []signal{
		host("editmysite.com"),
	}},
	{Slug: "blogger", Name: "Blogger", signals: []signal{
		gen("blogger", ""),
		attr("html", "xmlns:b", ""),
		host("www.blogger.com"),
		host("resources.blogblog.com"),
	}},
	{Slug: "bigcommerce", Name: "BigCommerce", signals: []signal{
		host("bigcommerce.com"),
	}},
	{Slug: "duda", Name: "Duda", signals: []signal{
		host("cdn-website.com"),
	}},
}
