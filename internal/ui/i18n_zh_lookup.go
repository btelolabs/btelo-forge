package ui

import "maps"

// The words of translating on the screen, kept apart from the rest.
func init() { maps.Copy(zh, zhLookup) }

var zhLookup = map[string]string{
	"Translate on screen":                                        "屏幕取词",
	"Translate on screen, or stop":                               "开启或关闭屏幕取词",
	"Say the word looked up aloud":                               "朗读取到的单词",
	"Translate on screen: on":                                    "屏幕取词：已开启",
	"Translate on screen: off":                                   "屏幕取词：已关闭",
	"Point at any word on the screen for its meaning and sound.": "指向屏幕上任意单词，即可看到释义、听到读音。",
	"Point at a word in any program, a web page, a PDF, a picture or a video, and what it means in its line appears beside it. A model of this computer explains it, so nothing leaves the computer unless you choose a service's model.": "在任何程序里指向一个单词，无论是网页、PDF、图片还是视频，它在这句话里的意思就会出现在旁边。解释由这台电脑上的模型完成，除非你选择在线服务的模型，否则内容不会离开这台电脑。",
	"Translating on the screen works on Windows for now": "屏幕取词目前只支持 Windows",
	"Open the tool":                        "打开工具",
	"On":                                   "已开启",
	"While %s is held":                     "按住 %s 时取词",
	"Turn on":                              "开启",
	"Loading %s…":                          "正在加载 %s…",
	"Translating…":                         "正在翻译…",
	"Checking what it means in this line…": "正在按这句话核对意思…",
	"The model gave no answer":             "模型没有给出回答",
	"The screen could not be read: %s":     "无法读取屏幕：%s",

	// The left of the tab.
	"Try it on these lines": "在这几行上试试",
	"The panel":             "浮窗预览",
	"Looked up (%d)":        "查词记录（%d）",
	"Clear the list":        "清空记录",
	"The words you look up are listed here, with what they meant where you saw them.": "查过的词会列在这里，连同它们在原句里的意思。",
	"Say it aloud":         "朗读",
	"Take it off the list": "从记录中删除",

	// The choices.
	"Looking up":                                       "取词方式",
	"Translate the word under the pointer":             "翻译鼠标指向的单词",
	"Turns it on and off":                              "开关热键",
	"Or look up while a key is held on its own:":       "或者单独按住一个键时取词：",
	"Rest on a word this long before it is looked up:": "鼠标在单词上停留多久后翻译：",
	"%s s":                              "%s 秒",
	"Languages":                         "语言",
	"Look up words of these languages:": "只翻译这些语言的词：",
	"Every language":                    "所有语言",
	"Words in other scripts are left alone. Of the languages written in Latin letters, such as English and German, the model is told which one a word is in when only one of them is chosen.": "其他文字的词不会被翻译。英语、德语这类都用拉丁字母的语言，只选其中一种时，会告诉模型单词是哪种语言。",
	"Translate into": "翻译成",
	"A word already in this language is explained in English.":                              "已经是这种语言的词，会用英语解释。",
	"Each word looked up is sent to %s":                                                     "查询的每个词都会发送给 %s",
	"Show a word looked up in another line as it was explained there, without asking again": "在别的句子里查过的词，直接显示当时的解释，不再询问模型",
	"Panel":            "浮窗",
	"Size of its text": "文字大小",
	"Only what it means in its line, without its other meanings": "只显示在这句话里的意思，不显示其他义项",
	"Pronunciation": "发音",
	"This computer has no voice to say words with.": "这台电脑没有可用于朗读的语音。",
	"Say each word aloud as it is looked up":        "取词时朗读单词",
	"One of the word's language":                    "按单词的语言自动选择",
	"Speed: %s×":                                    "语速：%s×",
	"Listen":                                        "试听",
	"Says the word again":                           "朗读热键",
	"Kept on this computer":                         "本机缓存",
	"%s answers and %s words said, %s. Each keeps up to %s; past that, the one used longest ago goes.": "已缓存 %s 条翻译、%s 条发音，共 %s。两者各最多保存 %s 条，超出后先删除最久没用过的。",
	"Medium":                  "中",
	"Large":                   "大",
	"Voice it is said in":     "朗读声音",
	"Clear what is kept":      "清空缓存",
	"Click again to clear it": "再点一次确认清空",
}
