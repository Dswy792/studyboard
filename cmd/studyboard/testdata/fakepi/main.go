// Command fakepi 是测试替身：模拟 pi --mode rpc 的 JSONL 输出协议。
// 启动即回放一段标准事件流（响应/增量/终稿/收尾），然后持续读 stdin
// 直到 EOF（保持存活的持久 agent 语义）。仅供 harness 单测使用。
package main

import (
	"bufio"
	"fmt"
	"os"
)

func main() {
	fmt.Println(`{"id":"x","type":"response","command":"prompt","success":true,"data":{"disposition":"started"}}`)
	fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"你"}}`)
	fmt.Println(`{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"好"}}`)
	fmt.Println(`{"type":"message_end","message":{"role":"assistant","content":[{"type":"text","text":"你好"}]}}`)
	fmt.Println(`{"type":"agent_settled","aborted":false}`)
	sc := bufio.NewScanner(os.Stdin)
	for sc.Scan() {
		// 持久 agent：吃掉后续命令（abort/new_session 等），保持存活。
	}
	select {}
}
