package alert

import (
	"strconv"
	"strings"

	"github.com/WhitenWhiten/topophany/internal/model"
	"github.com/WhitenWhiten/topophany/internal/view"
)

type notificationPhrases struct {
	incident, continuing, closed                  string
	checks, since, scope, previous, ended, lasted string
	silent, back, lastSeen, never, observer       string
	silenceDetail, group, testTitle, testText     string
	reasons                                       map[string]string
}

var phrasesByLanguage = map[string]notificationPhrases{
	"zh": {
		incident: "事件", continuing: "事件仍在持续", closed: "事件结束",
		checks: "检查", since: "开始时间", scope: "范围", previous: "此前发生次数", ended: "结束原因", lasted: "持续时间",
		silent: "观测点失联", back: "观测点恢复上报", lastSeen: "最近联系", never: "尚无上报", observer: "观测点",
		silenceDetail: "等待观测点恢复上报，当前检查状态未知。", group: "存在活跃事件的观测点",
		testTitle: "Topophany 通知测试", testText: "已请求测试此通知渠道。",
		reasons: map[string]string{"recovered": "检查恢复正常", "unconfirmed": "证据不足，无法确认是否恢复", "paused": "检查已暂停或处于维护", "changed": "检查已变更或移除"},
	},
	"ja": {
		incident: "インシデント", continuing: "継続中のインシデント", closed: "インシデント終了",
		checks: "チェック", since: "開始時刻", scope: "範囲", previous: "過去の発生回数", ended: "終了理由", lasted: "継続時間",
		silent: "観測点からの報告が途絶えました", back: "観測点からの報告が再開しました", lastSeen: "最終応答", never: "報告なし", observer: "観測点",
		silenceDetail: "報告が再開するまで、チェックの状態は不明です。", group: "インシデントが継続中の観測点",
		testTitle: "Topophany 通知テスト", testText: "この通知先へのテスト送信が要求されました。",
		reasons: map[string]string{"recovered": "チェックが正常に戻りました", "unconfirmed": "証拠が不足し、復旧を確認できません", "paused": "チェックが一時停止またはメンテナンス中です", "changed": "チェックが変更または削除されました"},
	},
}

// Localize presentation while retaining the event and all its evidence.
func (e Event) localized(v view.View, language string) Event {
	p, ok := phrasesByLanguage[language]
	if !ok {
		return e
	}
	line := func(label, value string) string { return label + "：" + value }
	switch {
	case e.Incident != nil:
		r := e.Incident
		name := v.IncidentTitle(model.Incident{Scope: r.Scope, Summary: r.Summary})
		checks := line(p.checks, strings.Join(r.Checks, ", "))
		lines := []string{checks}
		switch e.Kind {
		case "incident.opened", "incident.repeated":
			title := p.incident
			if e.Kind == "incident.repeated" {
				title = p.continuing
			}
			e.Title = "✖ " + line(title, name)
			lines = []string{view.Text(language, r.Summary), checks, line(p.since, stamp(r.Since))}
			if r.Previous > 0 {
				lines = append(lines, line(p.previous, strconv.Itoa(r.Previous)))
			}
		default:
			glyph := "○"
			if r.Ended == "recovered" {
				glyph = "●"
			}
			e.Title = glyph + " " + line(p.closed, name)
			reason := p.reasons[r.Ended]
			if reason == "" {
				reason = r.Ended
			}
			lines = append(lines, line(p.ended, reason), line(p.lasted, view.Duration(r.Closed.Sub(r.Since))))
		}
		e.Text = strings.Join(append(lines, line(p.scope, r.Scope)), "\n")
	case e.State != nil:
		name := e.Observer
		for _, observer := range v.Snapshot.Topology.Observers {
			if observer.ID == e.Observer && observer.Name != "" {
				name = observer.Name
				break
			}
		}
		seen := p.never
		if !e.State.LastSeen.IsZero() {
			seen = stamp(e.State.LastSeen)
		}
		e.Text = line(p.lastSeen, seen) + "\n" + line(p.observer, e.Observer)
		if e.Kind == "observer.silent" {
			e.Title = "○ " + line(p.silent, name)
			e.Text += "\n" + p.silenceDetail
		} else {
			e.Title = "● " + line(p.back, name)
		}
	case e.Kind == "notification.test":
		e.Title, e.Text = p.testTitle, p.testText
	}
	if len(e.Observers) > 0 {
		e.Text = line(p.group, strings.Join(e.Observers, ", ")) + "\n" + e.Text
	}
	return e
}
