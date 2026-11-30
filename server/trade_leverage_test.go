package server

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
)

// 杠杆设不上时必须拒绝下单，不能带着别的杠杆成交。
//
// # 为什么钉住这条（2026-11-30）
//
// 旧实现 SetLeverage 失败只 Warn 然后照常下单，台账里仍写调用方要的
// leverage。后果是账实不符：模型要求 10x，交易所因已有仓位拒绝改，
// 实际按 3x 成交，而台账记 10 —— 事后按台账算敞口会低估 3 倍多。
//
// 杠杆是用户显式指定的风险参数。擅自用别的值成交，等于替用户做了
// 他没做的决定。正确做法是拒绝并把交易所原文回给模型，由它决定
// 要不要换参数重试。
func TestOpenPositionRejectsWhenLeverageFails(t *testing.T) {
	e := newTradeE2E(t)
	ets := NewExecToolSet(e.pg, e.tts.gate, nil)
	fake := &fakeOkxTrader{
		lastPrice: "100",
		leverErr:  errors.New("OKX 51008: 已有仓位不允许修改杠杆"),
	}
	ets.clientOverride = fake

	ri := e.runInfo(t, &e.instID)
	ctx := agent.WithRunInfo(context.Background(), ri)
	out := callToolCtx(t, ctx, ets.openPosition(), map[string]any{
		"symbol":   e.symbol(t),
		"side":     "buy",
		"qty":      "1",
		"tp_price": "120",
		"sl_price": "80",
		"leverage": "10",
		"reason":   "杠杆失败测试",
	})

	if !strings.Contains(out, "杠杆") {
		t.Fatalf("错误应说明是杠杆问题，实际: %s", out)
	}
	if !strings.Contains(out, "未下单") {
		t.Errorf("错误应明确未下单，实际: %s", out)
	}
	// 关键：不能有实际下单动作
	for _, c := range fake.calls {
		if c == "PlaceOrder" || c == "PlaceAlgoOrder" {
			t.Errorf("杠杆失败后不该下单，实际调用了 %v", fake.calls)
			break
		}
	}

	// 台账里不应出现这一单（拒绝了就不该留记录）
	var n int64
	if err := e.pg.QueryRow(`SELECT COUNT(*) FROM trade_records WHERE task_id=$1 AND action='open'`,
		ri.TaskID).Scan(&n); err != nil {
		t.Fatalf("查台账: %v", err)
	}
	if n != 0 {
		t.Errorf("拒绝下单不该写台账，实际 %d 条", n)
	}
}

// 杠杆设置成功时，台账里的 leverage 必须是调用方要的那个值。
func TestOpenPositionRecordsRequestedLeverage(t *testing.T) {
	e := newTradeE2E(t)
	ets := NewExecToolSet(e.pg, e.tts.gate, nil)
	fake := &fakeOkxTrader{lastPrice: "100"}
	ets.clientOverride = fake

	ri := e.runInfo(t, &e.instID)
	ctx := agent.WithRunInfo(context.Background(), ri)
	out := callToolCtx(t, ctx, ets.openPosition(), map[string]any{
		"symbol":   e.symbol(t),
		"side":     "buy",
		"qty":      "1",
		"tp_price": "120",
		"sl_price": "80",
		"leverage": "7",
		"reason":   "杠杆落账测试",
	})
	if strings.Contains(out, "失败") || strings.Contains(out, "error") {
		t.Fatalf("不该失败: %s", out)
	}

	var lever string
	if err := e.pg.QueryRow(
		`SELECT COALESCE(leverage,'') FROM trade_records WHERE task_id=$1 AND action='open' ORDER BY id DESC LIMIT 1`,
		ri.TaskID).Scan(&lever); err != nil {
		t.Fatalf("查台账: %v", err)
	}
	if lever != "7" {
		t.Errorf("台账 leverage = %q，want \"7\"（必须是调用方指定的值）", lever)
	}
}

// 未指定 leverage 时用账户默认值（现为 1），且台账记的是实际生效值。
func TestOpenPositionUsesAccountDefaultLeverage(t *testing.T) {
	e := newTradeE2E(t)

	// 账户默认杠杆显式设 5，验证「不传就用它」而不是硬编码。
	if err := e.pg.UpsertExecAccountParams(db.ExecAccountParams{
		AccountID: e.acctID, PosMode: "net", MgnMode: "cross", Lever: "5",
	}); err != nil {
		t.Fatalf("写账户参数: %v", err)
	}

	ets := NewExecToolSet(e.pg, e.tts.gate, nil)
	ets.clientOverride = &fakeOkxTrader{lastPrice: "100"}

	ri2 := e.runInfo(t, &e.instID)
	ctx := agent.WithRunInfo(context.Background(), ri2)
	callToolCtx(t, ctx, ets.openPosition(), map[string]any{
		"symbol":   e.symbol(t),
		"side":     "buy",
		"qty":      "1",
		"tp_price": "120",
		"sl_price": "80",
		"reason":   "默认杠杆测试",
	})

	var lever string
	if err := e.pg.QueryRow(
		`SELECT COALESCE(leverage,'') FROM trade_records WHERE task_id=$1 AND action='open' ORDER BY id DESC LIMIT 1`,
		ri2.TaskID).Scan(&lever); err != nil {
		t.Fatalf("查台账: %v", err)
	}
	if lever != "5" {
		t.Errorf("未传 leverage 时应记账户默认 5，实际 %q", lever)
	}
}

// symbol 取本测试标的的 instId（tradeE2E 只存 id）。
func (e *tradeE2E) symbol(t *testing.T) string {
	t.Helper()
	var sym string
	if err := e.pg.QueryRow(`SELECT symbol FROM instruments WHERE id=$1`, e.instID).Scan(&sym); err != nil {
		t.Fatalf("读标的: %v", err)
	}
	return sym
}
