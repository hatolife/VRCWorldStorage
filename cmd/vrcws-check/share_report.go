package main

import (
	"fmt"
	"regexp"
	"strings"
)

var reportBuildPattern=regexp.MustCompile(`^v0\.0\.1\.([0-9]{8}-[0-9]{6}\.[0-9a-f]{7}|development\.development)$`)
var reportStepPattern=regexp.MustCompile(`^(0[1-9]|1[0-7])$`)

// 外部データ由来の詳細やパスを転記せず、共有用の固定項目だけを出力する。
func shareReport(build string,full,live,explorer bool,results []stepResult)string{
	var b strings.Builder
	if !reportBuildPattern.MatchString(build){build="unknown"}
	fmt.Fprintln(&b,"VRCWorldStorage 実機確認報告")
	fmt.Fprintln(&b,"Build:",build)
	fmt.Fprintf(&b,"Full regression: %t\nLive requests enabled: %t\nExplorer launch enabled: %t\n",full,live,explorer)
	fmt.Fprintln(&b,"自動確認（PASS は自動試験範囲のみ）:")
	pass,fail,skip,unknown:=0,0,0,0
	for _,r:=range results{
		if !reportStepPattern.MatchString(r.Number){unknown++;continue}
		status:=r.Status
		switch status{case "PASS":pass++;case "FAIL":fail++;case "SKIP":skip++;default:status="UNKNOWN";unknown++}
		fmt.Fprintf(&b,"%s %s\n",r.Number,status)
	}
	fmt.Fprintf(&b,"PASS=%d FAIL=%d SKIP=%d UNKNOWN=%d\n",pass,fail,skip,unknown)
	fmt.Fprintln(&b,"手動確認（OK / NG / 未確認 を記入）:")
	for _,label:=range []string{"Windows / VRCX または VRCX-0 の版","03 実ブラウザーでの設定操作","12 元アプリとの件数・所属・詳細照合","13 Explorer の表示・ドラッグ移動","14 実画像のアイコン表示","16 常駐認証・公式読み取り（許容性確認後のみ）","17 別ビルドで同一 PID・Build・再利用=true（許容性確認後のみ）","17 明示ログアウト・終了（許容性確認後のみ）"}{
		fmt.Fprintln(&b,label+": 未確認")
	}
	fmt.Fprintln(&b,"G2 実同期: 別途明示許可が必要（この報告では実施しない）")
	fmt.Fprintln(&b,"この報告に詳細ログ・個人情報・認証情報を追記しないでください。共有前に記入内容を確認してください。")
	return b.String()
}
