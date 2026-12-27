package core

import (
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

type iconRule struct {
	icon  ItemIcon
	terms []string
}

func suggest(shape, color, keywords string) iconRule {
	return iconRule{
		icon:  ItemIcon{Icon: slices.Index(IconNames[:], shape), Color: slices.Index(IconColors[:], color)},
		terms: strings.Fields(keywords),
	}
}

// First match wins. Prefer the service or expense over generic words such
// as "会员", "合同" and "账单" that often appear in the same name.
var itemIconRules = []iconRule{
	suggest("汽车", "蓝", "车险 汽车 交强险 车贷 车位 停车 车辆 年检 油卡 洗车 etc"),
	suggest("证件", "粉", "证件 身份证 护照 通行证 驾照 驾驶证 行驶证 居住证 签证 passport visa"),
	suggest("保险", "绿", "保险 保单 保费 社保 医保 寿险 重疾险 意外险 商业险 insurance"),
	suggest("住宅", "松", "房租 租房 租金 房贷 物业 房屋 住宅 公寓 rent mortgage"),
	suggest("水费", "蓝", "水费 自来水 供水 water"),
	suggest("电费", "棕", "电费 供电 电力 国家电网 electricity"),
	suggest("账单", "棕", "燃气 天然气 煤气 取暖 供暖"),
	suggest("网络", "蓝", "宽带 网费 网络 光纤 路由器 wifi broadband internet vpn"),
	suggest("手机", "绿", "话费 手机 流量包 流量卡 电话费 移动套餐 联通 电信 iphone mobile"),
	suggest("银行卡", "蓝", "信用卡 银行卡 贷记卡 招商银行 mastercard"),
	suggest("钱包", "绿", "花呗 借呗 白条 贷款 还款 钱包 支付宝 微信支付 分期 paypal loan"),

	suggest("音乐", "粉", "音乐 网易云 绿钻 酷狗 酷我 music spotify tidal"),
	suggest("耳机", "紫", "耳机 听书 播客 喜马拉雅 airpods podcast audible"),
	suggest("云盘", "蓝", "网盘 云盘 百度云 云存储 云空间 云备份 icloud onedrive dropbox"),
	suggest("邮箱", "蓝", "邮箱 邮件 gmail outlook email mail"),
	suggest("安全", "绿", "密码 安全 杀毒 证书 ssl https 1password bitwarden"),
	suggest("域名", "蓝", "域名 网址 网站 domain dns"),
	suggest("服务器", "绿", "服务器 主机 云服务 云计算 阿里云 腾讯云 华为云 云电脑 vps ecs nas aws hosting server"),
	suggest("电脑", "紫", "电脑 笔记本 软件 办公 人工智能 ai chatgpt openai claude gemini copilot cursor codex github office office365 wps notion adobe macbook"),
	suggest("游戏", "紫", "游戏 加速器 任天堂 steam switch xbox playstation psn"),
	suggest("阅读", "松", "阅读 读书 小说 电子书 图书 知乎 kindle"),
	suggest("相机", "棕", "相机 摄影 拍照 胶卷 camera"),
	suggest("电影", "棕", "电影院 电影票 影城 cinema"),
	suggest("视频", "紫", "视频 影视 电视 电影 爱奇艺 优酷 芒果tv 哔哩哔哩 b站 大会员 腾讯会员 腾讯体育 抖音 netflix youtube disney hbo iqiyi bilibili"),

	suggest("健身", "绿", "健身 瑜伽 游泳 运动 跑步 球馆 gym fitness keep"),
	suggest("咖啡", "棕", "咖啡 星巴克 瑞幸 coffee starbucks"),
	suggest("宠物", "棕", "宠物 猫粮 狗粮 猫咪 狗狗 pet"),
	suggest("医疗", "粉", "医疗 体检 医院 看病 牙科 疫苗 药费 挂号"),
	suggest("飞机", "蓝", "机票 航空 航班 飞机 flight"),
	suggest("火车", "绿", "火车 高铁 动车 地铁 公交 交通卡 12306 train"),
	suggest("旅行", "蓝", "旅行 旅游 酒店 民宿 携程 出差 hotel travel"),
	suggest("生日", "粉", "生日 寿辰 birthday"),
	suggest("礼物", "粉", "礼物 礼品 礼金 红包 gift"),
	suggest("购物", "棕", "购物 淘宝 天猫 京东 拼多多 山姆 盒马 超市 美团 饿了么 外卖 amazon"),
	suggest("优惠券", "粉", "优惠券 代金券 抵用券 coupon"),
	suggest("工作", "蓝", "工作 工资 薪资 薪水 公司 salary"),
	suggest("合同", "松", "合同 协议 保修 延保 租约 contract"),
	suggest("会员", "紫", "会员 订阅 年卡 月卡 季卡 vip svip premium subscription"),
	suggest("账单", "松", "账单 缴费 税费 学费 bill"),
}

// SuggestItemIcon returns nil to inherit the category when no keyword matches.
func SuggestItemIcon(name string) *ItemIcon {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return nil
	}
	name = strings.ToLower(norm.NFKC.String(name))
	name = strings.ReplaceAll(name, "wi-fi", "wifi")
	// Match Latin keywords as words, including next to Chinese text. For
	// example, "AI会员" matches "ai", but "mail" does not.
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	for _, rule := range itemIconRules {
		for _, term := range rule.terms {
			if !strings.Contains(name, term) {
				continue
			}
			if len(term) == utf8.RuneCountInString(term) && !slices.Contains(words, term) {
				continue
			}
			icon := rule.icon
			return &icon
		}
	}
	return nil
}
