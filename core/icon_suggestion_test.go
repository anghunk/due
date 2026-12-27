package core

import "testing"

func TestSuggestItemIcon(t *testing.T) {
	for _, test := range []struct{ name, shape, color string }{
		{"视频会员", "视频", "紫"},
		{"家庭汽车保险", "汽车", "蓝"},
		{"云服务器", "服务器", "绿"},
		{"咖啡机保修", "咖啡", "棕"},
		{"健身房年卡", "健身", "绿"},
		{"租房合同", "住宅", "松"},
		{"信用卡还款", "银行卡", "蓝"},
		{"电信宽带", "网络", "蓝"},
		{"水费账单", "水费", "蓝"},
		{"电费", "电费", "棕"},
		{"网易云音乐会员", "音乐", "粉"},
		{"  Ｓｐｏｔｉｆｙ Premium  ", "音乐", "粉"},
		{"阿里云盘", "云盘", "蓝"},
		{"我的iCloud+", "云盘", "蓝"},
		{"YouTube-Premium", "视频", "紫"},
		{"B站大会员", "视频", "紫"},
		{"家庭 Wi-Fi", "网络", "蓝"},
		{"AI订阅", "电脑", "紫"},
		{"会员", "会员", "紫"},
	} {
		icon := SuggestItemIcon(test.name)
		if icon == nil || IconNames[icon.Icon] != test.shape || IconColors[icon.Color] != test.color {
			t.Errorf("SuggestItemIcon(%q) = %+v, want %s / %s", test.name, icon, test.shape, test.color)
		}
	}
	for _, name := range []string{"", "  ", "周末安排", "paid", "parent", "mailbox"} {
		if icon := SuggestItemIcon(name); icon != nil {
			t.Errorf("SuggestItemIcon(%q) = %+v, want category fallback", name, icon)
		}
	}
}

func TestIconRules(t *testing.T) {
	for _, rule := range itemIconRules {
		i := rule.icon
		if i.Icon < 0 || i.Icon >= len(IconNames) || i.Color < 0 || i.Color >= len(IconColors) {
			t.Fatalf("unsupported icon %+v for %v", i, rule.terms)
		}
		for _, term := range rule.terms {
			if got := SuggestItemIcon(term); got == nil || *got != i {
				t.Errorf("keyword %q is shadowed or unreachable: got %+v, want %+v", term, got, i)
			}
		}
	}
}
