package app

import (
	"flag"
	"fmt"
	"strings"
)

var helpWords = map[string][2]string{
	"Get started":                            {"快速开始", "はじめに"},
	"Read what the TUI shows":                {"读取观测结果", "観測結果を確認する"},
	"Run":                                    {"运行采集器和 Worker", "Collector と Worker を実行する"},
	"Describe your network":                  {"配置拓扑", "トポロジーを設定する"},
	"Deploy":                                 {"部署", "デプロイ"},
	"Settings":                               {"设置", "設定"},
	"interface language: en, zh or ja":       {"界面语言，可选 en、zh、ja", "表示言語。en、zh、ja から選択"},
	"observer view (default all)":            {"观测点视角，默认为全部", "観測点を指定。既定ではすべて"},
	"print the view as JSON":                 {"以 JSON 输出视图", "ビューを JSON で出力"},
	"destination credential file":            {"保存凭据的文件", "認証情報の保存先"},
	"profile name to create/update":          {"要创建或更新的连接配置名称", "作成または更新する接続プロファイル名"},
	"HTTPS collector URL":                    {"采集器的 HTTPS URL", "Collector の HTTPS URL"},
	"expected project identity (required)":   {"预期的项目 ID（必填）", "接続先プロジェクト ID（必須）"},
	"private file containing a bearer token": {"保存 Bearer 令牌的私有文件", "Bearer トークンを保存した非公開ファイル"},
	"custom trusted server CA":               {"用于验证服务器的私有 CA", "サーバー認証に用いるプライベート CA"},
	"samples to read, newest first (1..500)": {"读取的样本数量（1…500），最新在前", "読み取るサンプル数（1～500）。新しい順"},
	"registered Windows service name":        {"已注册的 Windows 服务名称", "登録済みの Windows サービス名"},
}

func helpLocale(language string) int {
	switch language {
	case "zh":
		return 0
	case "ja":
		return 1
	default:
		return -1
	}
}

func localizedRootHelp(language string) string {
	index := helpLocale(language)
	if index < 0 {
		return help
	}
	lines := strings.Split(help, "\n")
	for i, line := range lines {
		if translated, ok := helpWords[line]; ok {
			lines[i] = translated[index]
		}
	}
	return strings.Join(lines, "\n")
}

func localizeUsage(f *flag.FlagSet) {
	defaultUsage := f.Usage
	f.Usage = func() {
		language := localeLanguage()
		if lang := f.Lookup("lang"); lang != nil {
			language = lang.Value.String()
		}
		index := helpLocale(language)
		if index < 0 {
			defaultUsage()
			return
		}
		prefix := [2]string{"用法", "使い方"}
		name := f.Name()
		if name != "topo" {
			name = "topo " + name
		}
		fmt.Fprintf(f.Output(), "%s %s [options]\n", prefix[index], name)
		// Only descriptions are localized. Flag names, defaults and explicit
		// backquoted metavariables still come from the standard flag package.
		original := make(map[*flag.Flag]string)
		f.VisitAll(func(option *flag.Flag) {
			if translated, ok := helpWords[option.Usage]; ok {
				original[option] = option.Usage
				option.Usage = translated[index]
			}
		})
		defer func() {
			for option, usage := range original {
				option.Usage = usage
			}
		}()
		f.PrintDefaults()
	}
}
