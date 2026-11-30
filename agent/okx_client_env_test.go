package agent

import (
	"strings"
	"testing"
)

// 环境标志必须以 --live / --demo **参数**形式传，不能只靠 OKX_DEMO 环境变量。
//
// # 为什么钉住这条（2026-11-30 线上 50101）
//
// CLI 的 resolveDemo 顺序：
//
//	if (cli.live === true) return false;
//	if (cli.demo === true) return true;
//	return process.env.OKX_DEMO === "1"
//	    || process.env.OKX_DEMO === "true"
//	    || (toml.demo ?? false);
//
// 旧实现实盘时传 `OKX_DEMO=`（空串），以为「空串等于未设置」。但空串
// 既不等于 "1" 也不等于 "true"，`||` 会继续求值落到 config.toml 的
// profile.demo —— 容器里 default_profile 是 okxdemo(demo=true)，
// 于是实盘 key 被当模拟盘用，OKX 返回 50101。
//
// --live 是全局选项且优先级最高（`cli.live === true` 立即返回 false），
// 所以必须显式传它。
func TestBuildArgsForcesEnvironmentFlag(t *testing.T) {
	cases := []struct {
		name string
		demo bool
		want string
		bad  string
	}{
		{"实盘必须带 --live", false, "--live", "--demo"},
		{"模拟盘必须带 --demo", true, "--demo", "--live"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cred := &OkxCredential{APIKey: "k", SecretKey: "s", Passphrase: "p", Demo: tc.demo}
			args := buildArgs([]string{"account", "balance"}, cred)
			joined := strings.Join(args, " ")

			if !strings.Contains(joined, tc.want) {
				t.Errorf("缺少 %s（会落到 config.toml 的 profile.demo）: %v", tc.want, args)
			}
			if strings.Contains(joined, tc.bad) {
				t.Errorf("不该出现 %s（与 %s 互斥，CLI 会直接报错）: %v", tc.bad, tc.want, args)
			}
			if args[len(args)-1] != "--json" {
				t.Errorf("--json 应在末尾: %v", args)
			}
		})
	}
}

// --version 这类探活不该带交易模式标志。
func TestBuildArgsSkipsFlagForVersionProbe(t *testing.T) {
	cred := &OkxCredential{APIKey: "k", SecretKey: "s", Passphrase: "p", Demo: false}
	args := buildArgs([]string{"--version"}, cred)
	joined := strings.Join(args, " ")

	if strings.Contains(joined, "--live") || strings.Contains(joined, "--demo") {
		t.Errorf("--version 不该带环境标志: %v", args)
	}
}

// 没有凭证时也不该凭空加标志（否则 CLI 会因 --live 去读 config.toml 的 key）。
func TestBuildArgsNoCredOmitted(t *testing.T) {
	args := buildArgs([]string{"account", "balance"}, nil)
	joined := strings.Join(args, " ")
	if strings.Contains(joined, "--live") || strings.Contains(joined, "--demo") {
		t.Errorf("无凭证时不该加环境标志: %v", args)
	}
}
