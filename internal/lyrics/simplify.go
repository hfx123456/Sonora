package lyrics

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"
)

// tsCharacters is OpenCC's table of traditional characters and their
// simplified forms, the commonest first (Apache-2.0, licenses/OpenCC-LICENSE).
//
//go:embed TSCharacters.txt
var tsCharacters string

var simplified = sync.OnceValue(func() map[rune]rune {
	m := map[rune]rune{}
	for _, line := range strings.Split(tsCharacters, "\n") {
		k, v, _ := strings.Cut(line, "\t")
		to := strings.Fields(v)
		if kr := []rune(k); len(kr) == 1 && len(to) > 0 && len([]rune(to[0])) == 1 {
			m[kr[0]] = []rune(to[0])[0]
		}
	}
	return m
})

// Chinese reports whether lyrics are in Chinese: Han characters without
// Japanese kana or Korean hangul among them.
func Chinese(lines []Line) bool {
	han := false
	for _, l := range lines {
		for _, r := range l.Text {
			if unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
				return false
			}
			han = han || unicode.Is(unicode.Han, r)
		}
	}
	return han
}

// shinjitaiToSimplified maps common Japanese Shinjitai characters that are not
// covered by OpenCC's Traditional-to-Simplified table to their Simplified forms
// so Japanese, Simplified Chinese, and Traditional Chinese titles/artists match.
var shinjitaiToSimplified = map[rune]rune{
	'亜': '亚', '悪': '恶', '圧': '压', '囲': '围', '医': '医', '壱': '壹', '営': '营',
	'栄': '荣', '駅': '驿', '円': '圆', '塩': '盐', '応': '应', '桜': '樱', '奥': '奥',
	'価': '价', '仮': '假', '画': '画', '会': '会', '壊': '坏', '懐': '怀', '絵': '绘',
	'拡': '扩', '覚': '觉', '学': '学', '楽': '乐', '渇': '渴', '勧': '劝', '巻': '卷',
	'寛': '宽', '歓': '欢', '漢': '汉', '関': '关', '観': '观', '気': '气', '帰': '归',
	'亀': '龟', '偽': '伪', '犠': '牺', '旧': '旧', '拠': '据', '挙': '举', '挟': '挟',
	'峡': '峡', '狭': '狭', '郷': '乡', '響': '响', '暁': '晓', '区': '区', '駆': '驱',
	'勲': '勋', '薫': '熏', '径': '径', '恵': '惠', '掲': '揭', '渓': '溪', '経': '经',
	'蛍': '萤', '軽': '轻', '継': '继', '鶏': '鸡', '芸': '艺', '撃': '击', '欠': '欠',
	'研': '研', '県': '县', '倹': '俭', '剣': '剑', '険': '险', '圏': '圈', '検': '检',
	'権': '权', '献': '献', '厳': '严', '効': '效', '広': '广', '鉱': '矿', '構': '构',
	'号': '号', '国': '国', '黒': '黑', '穀': '谷', '砕': '碎', '済': '济', '斎': '斋',
	'剤': '剂', '冊': '册', '雑': '杂', '参': '参', '惨': '惨', '桟': '栈',
	'蚕': '蚕', '賛': '赞', '残': '残', '糸': '丝', '歯': '齿', '児': '儿', '辞': '辞',
	'湿': '湿', '実': '实', '写': '写', '社': '社', '釈': '释', '寿': '寿', '収': '收',
	'従': '从', '渋': '涩', '獣': '兽', '縦': '纵', '粛': '肃', '処': '处', '緒': '绪',
	'叙': '叙', '奨': '奖', '将': '将', '焼': '烧', '称': '称', '証': '证', '乗': '乘',
	'剰': '剩', '壌': '壤', '嬢': '嬢', '条': '条', '浄': '净', '状': '状', '畳': '叠',
	'譲': '让', '醸': '酿', '嘱': '嘱', '触': '触', '寝': '寝', '慎': '慎', '真': '真',
	'尽': '尽', '図': '图', '粋': '粹', '酔': '醉', '穂': '穗', '随': '随', '髄': '髓',
	'数': '数', '枢': '枢', '瀬': '濑', '声': '声', '斉': '齐', '静': '静', '窃': '窃',
	'摂': '摄', '節': '节', '専': '专', '浅': '浅', '戦': '战', '践': '践', '銭': '钱',
	'潜': '潜', '繊': '纤', '禅': '禅', '双': '双', '壮': '壮', '争': '争', '荘': '庄',
	'捜': '搜', '挿': '插', '巣': '巢', '総': '总', '騒': '骚', '増': '增', '蔵': '藏',
	'臓': '脏', '即': '即', '属': '属', '続': '续', '堕': '堕', '対': '对', '体': '体',
	'帯': '带', '滞': '滞', '台': '台', '滝': '泷', '択': '择', '沢': '泽', '単': '单',
	'担': '担', '胆': '胆', '団': '团', '弾': '弹', '断': '断', '痴': '痴', '遅': '迟',
	'昼': '昼', '虫': '虫', '鋳': '铸', '庁': '厅', '聴': '听', '鎮': '镇', '逓': '递',
	'鉄': '铁', '転': '转', '点': '点', '伝': '传', '党': '党', '盗': '盗', '灯': '灯',
	'当': '当', '闘': '斗', '徳': '德', '独': '独', '読': '读', '届': '届', '縄': '绳',
	'弐': '贰', '悩': '恼', '脳': '脑', '覇': '霸', '拝': '拜', '廃': '废', '売': '卖',
	'麦': '麦', '発': '发', '髪': '发', '抜': '拔', '晩': '晚', '蛮': '蛮', '秘': '秘',
	'浜': '滨', '敏': '敏', '瓶': '瓶', '払': '拂', '仏': '佛', '並': '并', '変': '变',
	'辺': '边', '弁': '辩', '舗': '铺', '宝': '宝', '豊': '丰', '没': '没', '翻': '翻',
	'満': '满', '黙': '默', '戻': '戾', '弥': '弥', '薬': '药', '訳': '译', '薮': '薮',
	'与': '与', '予': '予', '余': '余', '誉': '誉', '揺': '摇', '様': '样', '謡': '谣',
	'来': '来', '頼': '赖', '乱': '乱', '覧': '览', '略': '略', '両': '两', '猟': '猎',
	'緑': '绿', '涙': '泪', '塁': '垒', '励': '励', '礼': '礼', '隷': '隶', '霊': '灵',
	'齢': '龄', '暦': '历', '歴': '历', '恋': '恋', '錬': '炼', '炉': '炉', '労': '劳',
	'郎': '郎', '朗': '朗', '楼': '楼', '録': '录', '湾': '湾',
}

// SimplifyText converts traditional and Japanese Shinjitai characters to their
// common simplified forms.
//
// shortcut: character by character, so the few that simplify two ways
// take the commoner (乾坤 becomes 干坤); OpenCC's phrase table fixes those
// if listeners notice.
func SimplifyText(text string) string {
	m := simplified()
	return strings.Map(func(r rune) rune {
		if s, ok := m[r]; ok {
			return s
		}
		if s, ok := shinjitaiToSimplified[r]; ok {
			return s
		}
		return r
	}, text)
}

// Simplify converts both the lines and their timed words.
func Simplify(lines []Line) {
	for i := range lines {
		lines[i].Text = SimplifyText(lines[i].Text)
		for j := range lines[i].Words {
			lines[i].Words[j].Text = SimplifyText(lines[i].Words[j].Text)
		}
	}
}
