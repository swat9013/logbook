package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/swat9013/logbook/internal/logbook"
)

var errHelp = errors.New("ヘルプを表示する")

type helpCommand struct {
	name, synopsis, summary, examples string
}

type helpGroup struct {
	title    string
	commands []helpCommand
}

// 引数を変えるときは、パーサーと合わせてヘルプの構文も更新する。
var rootHelp = []helpGroup{
	{"DB を探す・用意する", []helpCommand{
		{"index", "[--all]", "登録済み DB の絶対 path を一覧する", "logbook index\nlogbook index --all"},
		{"create", "<db> --writer <書き手> [--writer <書き手>]... [--label <文>]", "DB を作って索引に登録する", "logbook create ./job.db --writer sender --writer receiver"},
		{"register", "<db> [--label <文>]", "既存の DB を索引に登録する", "logbook register ./job.db --label '作業記録'"},
		{"add-writer", "<db> --writer <書き手> [--writer <書き手>]...", "DB に書き手を足す", "logbook add-writer ./job.db --writer reviewer"},
		{"close", "<db> --by <書き手> [--file <理由の path>]", "DB を閉じる", "logbook close ./job.db --by sender"},
	}},
	{"行を読む・追う", []helpCommand{
		{"tail", "[<db>]", "登録済みの開いている DB 全体の直近 10 行と新着を表示する", "logbook tail\nlogbook tail /path/to/job.db"},
		{"rows", "<db> [--writer <書き手>] [--kind <種類>] [--after <ref>]...", "全行または条件に合う行を JSON で読む", "logbook rows ./job.db --after sender:2"},
		{"unread", "<db> --reader <読み手>", "自分に宛てた未読の行を読む", "logbook unread ./job.db --reader receiver"},
		{"open-requests", "<db> --to <宛先>", "返答も取り消しもない依頼を読む", "logbook open-requests ./job.db --to receiver"},
		{"unhandled", "<db> --to <宛先>", "退いた宛先に代わって扱う行を読む", "logbook unhandled ./job.db --to receiver"},
		{"watch", "<db> --reader <読み手> [--interval <秒>]", "未読の行と新たに宛てられた行を JSON で追う", "logbook watch ./job.db --reader receiver"},
	}},
	{"行を書く・受信を確かめる", []helpCommand{
		{"post", "<db> --from <書き手> --to <宛先> --kind request|notice|reply --file <path> [--header-file <path>] [--reply-to <ref> [--first-reply]] [--key <鍵>]", "依頼・知らせ・返答を書く", "logbook post ./job.db --from sender --to receiver --kind request --file request.txt"},
		{"record", "<db> --from <書き手> --file <path> [--header-file <path>] [--key <鍵>]", "宛先のない記録を書く", "logbook record ./job.db --from sender --file status.txt"},
		{"cancel", "<db> <ref> --from <書き手> --file <理由の path> [--key <鍵>]", "自分が書いた未回答の依頼を取り消す", "logbook cancel ./job.db sender:1 --from sender --file reason.txt"},
		{"ack", "<db> <ref>... --reader <読み手>", "読んだ印を付ける", "logbook ack ./job.db sender:1 --reader receiver"},
		{"wait-ack", "<db> <ref> --timeout <秒> [--interval <秒>]", "読んだ印・返答・取り消しを待つ", "logbook wait-ack ./job.db sender:1 --timeout 10"},
	}},
	{"人との受け渡し・使い方", []helpCommand{
		{"worklist", "<command> [<引数>...]", "人への問い・依頼・知らせを扱う", "logbook worklist pending --all"},
		{"help", "[<command> | worklist <command>]", "コマンド一覧や個別のヘルプを表示する", "logbook help tail\nlogbook help worklist ask"},
		{"guide", "[logbook | worklist]", "使い方の目次や手順を読む", "logbook guide logbook"},
		{"version", "", "binary と契約の版を確認する", "logbook version"},
	}},
}

var worklistHelp = []helpGroup{
	{"出し手", []helpCommand{
		{"create", "<db> --asker <出し手> [--asker <出し手>]... [--handler <名前>] [--label <文>]", "worklist を作って索引に登録する", "logbook worklist create ./job.db --asker agent"},
		{"ask", "<db> --from <出し手> --file <path> --question-file <path> [--header-file <path>] [--key <鍵>]", "人に問いを出す", "logbook worklist ask ./job.db --from agent --file body.txt --question-file question.json"},
		{"request", "<db> --from <出し手> --file <path> [--header-file <path>] [--key <鍵>]", "人に依頼する", "logbook worklist request ./job.db --from agent --file request.txt"},
		{"notify", "<db> --from <出し手> --file <path> [--header-file <path>] [--key <鍵>]", "人に知らせる", "logbook worklist notify ./job.db --from agent --file notice.txt"},
		{"reask", "<db> <ref> --from <出し手> --file <path> [--header-file <path>] [--key <鍵>]", "返答を受けた問いや依頼を出し直す", "logbook worklist reask ./job.db handler:2 --from agent --file followup.txt"},
	}},
	{"受け手", []helpCommand{
		{"pending", "(<db> | --all)", "応答や確認を待っている項目を読む", "logbook worklist pending --all"},
		{"answer", "<db> <ref> (--option <label> | --file <path>) [--key <鍵>]", "問いに答える", "logbook worklist answer ./job.db agent:1 --file answer.txt"},
		{"reply", "<db> <ref> --file <path> [--key <鍵>]", "依頼に返答する", "logbook worklist reply ./job.db agent:2 --file reply.txt"},
		{"ack", "<db> <ref>...", "読んだ印を付ける", "logbook worklist ack ./job.db agent:3"},
		{"wait", "<db> --reader <読み手> [--interval <秒>] [--timeout <秒>]", "自分宛ての未読の行を待つ", "logbook worklist wait ./job.db --reader agent --timeout 30"},
	}},
}

func isHelpFlag(arg string) bool {
	return arg == "-h" || arg == "--help"
}

// helpTopic は引数から既知のコマンド名を最も深い階層まで選ぶ。
func helpTopic(args []string) []string {
	groups := rootHelp
	depth := 0
	if len(args) > 0 && args[0] == "worklist" {
		depth, groups = 1, worklistHelp
	}
	if len(args) > depth && findHelp(groups, args[depth]) != nil {
		depth++
	}
	return args[:depth]
}

func findHelp(groups []helpGroup, name string) *helpCommand {
	for _, group := range groups {
		for i := range group.commands {
			if group.commands[i].name == name {
				return &group.commands[i]
			}
		}
	}
	return nil
}

func helpSynopsis(topic []string) string {
	if len(topic) == 0 {
		return "logbook <command> [<引数>...]"
	}
	command := commandHelp(topic)
	return strings.TrimSpace("logbook " + strings.Join(topic, " ") + " " + command.synopsis)
}

func commandHelp(topic []string) *helpCommand {
	if len(topic) == 2 {
		return findHelp(worklistHelp, topic[1])
	}
	return findHelp(rootHelp, topic[0])
}

func writeHelp(stdout io.Writer, topic []string) error {
	var out strings.Builder
	fmt.Fprintln(&out, "使い方: "+helpSynopsis(topic))
	name := strings.Join(topic, " ")
	switch name {
	case "":
		fmt.Fprintln(&out, "\n依頼・知らせ・返答を、受信を確かめられる行として受け渡す。")
		writeHelpGroups(&out, rootHelp)
		fmt.Fprint(&out, "\n開いている登録済み DB をまとめて追うには logbook tail を使う。\n1 冊を指定するには logbook index で path（絶対 path）を確認する。\n閉じた DB も探すには logbook index --all を使う。\n例: logbook tail /path/to/job.db\n\n個別の構文は logbook help <command>、手順は logbook guide。\n")
	default:
		command := commandHelp(topic)
		fmt.Fprintln(&out, "\n"+command.summary+"。")
		switch name {
		case "tail":
			fmt.Fprintln(&out, "\n<db> を省くと、全 DB 合計の直近 10 行と新着を DB の path 付きで表示する。\n新しい登録も自動で追い、Ctrl+C で終了する。\n1 冊を指定するには logbook index で path（絶対 path）を確認する。\n閉じた DB も探すには logbook index --all を使う。\n<db> を指定した場合は閉じる行を表示するか Ctrl+C で終了する。読んだ印は付かず、未読はそのまま。")
		case "index":
			fmt.Fprintln(&out, "\n--all を付けると閉じた DB も一覧に含める。")
		case "worklist":
			writeHelpGroups(&out, worklistHelp)
			fmt.Fprintln(&out, "\n個別の構文は logbook help worklist <command>、手順は logbook guide worklist。")
		}
		fmt.Fprintln(&out, "\n例:")
		for _, example := range strings.Split(command.examples, "\n") {
			fmt.Fprintln(&out, "  "+example)
		}
	}
	// stdout の pipe が閉じた場合も、write のエラーとして報告する。
	brokenPipe := make(chan os.Signal, 1)
	signal.Notify(brokenPipe, syscall.SIGPIPE)
	defer signal.Stop(brokenPipe)
	if _, err := io.WriteString(stdout, out.String()); err != nil {
		return &logbook.Error{Code: "output_error", Message: fmt.Sprintf("ヘルプの出力を書けない: %v", err)}
	}
	return nil
}

func writeHelpGroups(out *strings.Builder, groups []helpGroup) {
	fmt.Fprintln(out, "\nコマンド一覧:")
	for _, group := range groups {
		fmt.Fprintln(out, "\n"+group.title)
		for _, command := range group.commands {
			fmt.Fprintf(out, "  %-14s %s\n", command.name, command.summary)
		}
	}
}
