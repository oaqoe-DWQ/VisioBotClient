package llm

import "strings"

// AppPackages maps app display names to Android package names
var AppPackages = map[string]string{
	// Social & Messaging (社交和通讯)
	"微信":          "com.tencent.mm",
	"wechat":      "com.tencent.mm",
	"qq":          "com.tencent.mobileqq",
	"QQ":          "com.tencent.mobileqq",
	"微博":          "com.sina.weibo",
	"weibo":       "com.sina.weibo",
	"抖音":          "com.ss.android.ugc.aweme",
	"douyin":      "com.ss.android.ugc.aweme",
	"快手":          "com.smile.gifmaker",
	"kuaishou":    "com.smile.gifmaker",
	"小红书":         "com.xingin.xhs",
	"xiaohongshu": "com.xingin.xhs",
	"bilibili":    "tv.danmaku.bili",
	"B站":          "tv.danmaku.bili",
	"telegram":    "org.telegram.messenger",
	"whatsapp":    "com.whatsapp",
	"facebook":    "com.facebook.katana",
	"instagram":   "com.instagram.android",
	"twitter":     "com.twitter.android",
	"x":           "com.twitter.android",

	// E-commerce (电商)
	"淘宝":        "com.taobao.taobao",
	"taobao":    "com.taobao.taobao",
	"京东":        "com.jingdong.app.mall",
	"jd":        "com.jingdong.app.mall",
	"拼多多":       "com.xunmeng.pinduoduo",
	"pinduoduo": "com.xunmeng.pinduoduo",
	"amazon":    "com.amazon.mShop.android.shopping",
	"ebay":      "com.ebay.mobile",

	// Food Delivery (外卖)
	"美团":       "com.sankuai.meituan",
	"meituan":  "com.sankuai.meituan",
	"饿了么":      "me.ele",
	"eleme":    "me.ele",
	"大众点评":     "com.dianping.v1",
	"dianping": "com.dianping.v1",

	// Maps & Navigation (地图导航)
	"高德地图":       "com.autonavi.minimap",
	"gaode":      "com.autonavi.minimap",
	"百度地图":       "com.baidu.BaiduMap",
	"baidumap":   "com.baidu.BaiduMap",
	"googlemaps": "com.google.android.apps.maps",
	"maps":       "com.google.android.apps.maps",

	// Productivity (生产力)
	"gmail":    "com.google.android.gm",
	"邮箱":       "com.google.android.gm",
	"chrome":   "com.android.chrome",
	"浏览器":      "com.android.chrome",
	"设置":       "com.android.settings",
	"settings": "com.android.settings",

	// System
	"home":     "com.miui.home",
	"桌面":       "com.miui.home",
	"launcher": "com.miui.home",
}

// GetPackageName returns the Android package name for an app display name
func GetPackageName(appName string) string {
	if pkg, ok := AppPackages[appName]; ok {
		return pkg
	}
	// Try case-insensitive match
	for k, v := range AppPackages {
		if strings.EqualFold(k, appName) {
			return v
		}
	}
	return "" // Not found
}

// GetAppName returns the display name for a package name
func GetAppName(packageName string) string {
	for k, v := range AppPackages {
		if v == packageName {
			return k
		}
	}
	return packageName // Return package name if not found
}
