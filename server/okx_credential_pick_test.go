package server

import (
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
)

func mkCand(id int64, hint string, demo bool) okxCandidate {
	return okxCandidate{
		ID: id, Hint: hint, Demo: demo,
		Cred: &agent.OkxCredential{APIKey: "k" + hint, SecretKey: "s", Passphrase: "p", Demo: demo},
	}
}

// 第一条失效、第二条可用 → 必须选第二条，不能因为「最新启用」就用失效的那把。
//
// # 这是 2026-11-30 线上事故的复刻
//
// 唯一启用的 id=11 在 OKX 侧已失效，两条能用的都处于禁用状态。
// 旧实现只看 enabled 就 return，系统启动后必然 50101。
func TestPickOkxCredentialSkipsDeadKey(t *testing.T) {
	cands := []okxCandidate{
		mkCand(12, "newest", false), // 最新，但失效
		mkCand(11, "middle", false), // 可用
		mkCand(10, "oldest", false),
	}
	probe := func(c okxCandidate) (bool, string) {
		if c.ID == 12 {
			return false, "API Key 已过期或被禁用（50001）—— 请到 OKX 重新生成"
		}
		return true, ""
	}

	picked, note := pickOkxCredential(cands, probe)
	if picked == nil {
		t.Fatal("应选中第二条，实际 nil")
	}
	if picked.ID != 11 {
		t.Errorf("应选 id=11，实际 id=%d", picked.ID)
	}
	if !strings.Contains(note, "探测通过") {
		t.Errorf("note 应说明探测通过，实际 %q", note)
	}
	if !strings.Contains(note, "前 1 条") {
		t.Errorf("note 应提示跳过了 1 条，实际 %q", note)
	}
}

// 全部 key 类失败 → 返回 nil（清空，别用确定无效的 key）。
func TestPickOkxCredentialAllDeadReturnsNil(t *testing.T) {
	cands := []okxCandidate{
		mkCand(11, "a", false),
		mkCand(10, "b", false),
	}
	probe := func(c okxCandidate) (bool, string) {
		return false, "API Key 无效（50111）—— 请确认 key 与 passphrase 抄写正确"
	}

	picked, _ := pickOkxCredential(cands, probe)
	if picked != nil {
		t.Errorf("全失败应返回 nil，实际 id=%d", picked.ID)
	}
}

// 网络故障不能把 key 判死：全部失败但有网络故障时，沿用那把。
//
// 否则一次启动瞬间的网络抖动会让系统没有任何 key 可用。
func TestPickOkxCredentialNetworkFailureNotFatal(t *testing.T) {
	cands := []okxCandidate{
		mkCand(11, "a", false),
		mkCand(10, "b", false),
	}
	probe := func(c okxCandidate) (bool, string) {
		return false, "连不上 OKX（网络或代理问题，不是 key 问题）：dial tcp: timeout"
	}

	picked, note := pickOkxCredential(cands, probe)
	if picked == nil {
		t.Fatal("网络故障时不该返回 nil（否则系统裸奔）")
	}
	if picked.ID != 11 {
		t.Errorf("应沿用第一条，实际 id=%d", picked.ID)
	}
	if !strings.Contains(note, "网络故障") {
		t.Errorf("note 应说明网络故障，实际 %q", note)
	}
}

// key 类失败在前、网络故障在后 → 优先沿用网络故障那条，而不是选确定无效的。
func TestPickOkxCredentialPrefersNetworkOverDead(t *testing.T) {
	cands := []okxCandidate{
		mkCand(12, "dead", false),
		mkCand(11, "netfail", false),
	}
	probe := func(c okxCandidate) (bool, string) {
		if c.ID == 12 {
			return false, "API Key 无效（50111）"
		}
		return false, "连不上 OKX（网络或代理问题，不是 key 问题）"
	}

	picked, _ := pickOkxCredential(cands, probe)
	if picked == nil {
		t.Fatal("不该返回 nil")
	}
	if picked.ID != 11 {
		t.Errorf("应选网络故障那条(11)，实际 id=%d", picked.ID)
	}
}

// 探测通过时，demo 标志必须原样带出 —— 环境错配会报 50101。
func TestPickOkxCredentialPreservesDemoFlag(t *testing.T) {
	cands := []okxCandidate{mkCand(11, "demo-key", true)}
	probe := func(c okxCandidate) (bool, string) { return true, "" }

	picked, _ := pickOkxCredential(cands, probe)
	if picked == nil || !picked.Demo {
		t.Error("demo 标志丢失（会被当成实盘 key，OKX 返回 50101）")
	}
}
