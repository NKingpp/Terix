package agent

import "testing"

// 网络故障与 key 无效必须能区分开。
//
// # 为什么这条重要（2026-11-30）
//
// 探测时如果把网络故障当成「key 坏了」，一次临时的 TLS 抖动就会让
// 启动后没有任何 key 可用 —— 系统直接裸奔。实测就是这么踩到的：
// 容器里 Go 直连 www.okx.com 超时，而 CLI 能通。
func TestIsNetworkFailure(t *testing.T) {
	cases := []struct {
		name string
		why  string
		want bool
	}{
		// ---- 网络类：应判 true ----
		{"Go 直连超时", "连不上 OKX（网络或代理问题，不是 key 问题）：Get \"https://www.okx.com\": net/http: TLS handshake timeout", true},
		{"CLI fetch 失败", "Error: fetch failed", true},
		{"DNS 失败", "getaddrinfo ENOTFOUND www.okx.com", true},
		{"连接被拒", "connect ECONNREFUSED 1.2.3.4:443", true},
		{"连接重置", "read ECONNRESET", true},
		{"TLS 错误", "unable to verify the first certificate", true},
		{"socket hang up", "socket hang up", true},
		{"CLI 不可用", "okx CLI 不可用：找不到 okx 命令", true},

		// ---- 业务错误：应判 false ----
		{"环境不匹配 50101", "Error: APIKey does not match current environment. Code: 50101", false},
		{"passphrase 错 50105", "Error: Request header OK-ACCESS-PASSPHRASE incorrect. Code: 50105", false},
		{"key 无效 50111", "Error: API Key invalid. Code: 50111", false},
		{"key 过期 50001", "Error: API Key expired. Code: 50001", false},
		{"签名错 50113", "Error: Invalid Sign. Code: 50113", false},
		{"杠杆拒绝 51008", "Error: leverage change is not allowed. Code: 51008", false},

		// ---- 边界 ----
		{"凭据为空", "凭据为空", false},
		{"空串", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := IsNetworkFailure(tc.why)
			if got != tc.want {
				t.Errorf("IsNetworkFailure(%q) = %v, want %v", tc.why, got, tc.want)
			}
		})
	}
}
