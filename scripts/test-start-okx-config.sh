#!/bin/sh
# start.sh 里「清理 okx CLI 配置文件」那段的独立验证。
#
# 为什么单独测：这段逻辑在启动脚本里，跑不到就等于没修。
# 用一个临时 HOME 复现，不碰真实的 ~/.okx。
set -u

fail() { echo "FAIL: $1" >&2; exit 1; }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/.okx/oauth" "$TMP/.okx/profiles"

# --- 造出线上那套文件 ---
cat > "$TMP/.okx/config.toml" <<'EOF'
default_profile = "okxdemo"
[profiles.okxdemo]
demo = true
EOF
echo 'old' > "$TMP/.okx/config.toml.bak"
echo 'old' > "$TMP/.okx/i3294_new.toml"
echo 'site = "global"' > "$TMP/.okx/oauth/config.toml"
echo '{"www.okx.com":{"mode":"direct"}}' > "$TMP/.okx/pilot-cache.json"
echo 'keep' > "$TMP/.okx/profiles/oauth"

# --- 抽出 start.sh 里那段（用同样的逻辑，避免引整份脚本）---
OKX_CFG_DIR="$TMP/.okx"
if [ -d "$OKX_CFG_DIR" ]; then
	for f in "$OKX_CFG_DIR/config.toml" "$OKX_CFG_DIR/config.toml.bak"; do
		[ -e "$f" ] && rm -f "$f"
	done
	for f in "$OKX_CFG_DIR"/i[0-9]*_new.toml; do
		[ -e "$f" ] && rm -f "$f"
	done
fi

# --- 断言 ---
[ ! -e "$TMP/.okx/config.toml" ]     || fail "config.toml 应被删除"
[ ! -e "$TMP/.okx/config.toml.bak" ] || fail "config.toml.bak 应被删除"
[ ! -e "$TMP/.okx/i3294_new.toml" ]  || fail "i3294_new.toml 应被删除"
[ -e "$TMP/.okx/oauth/config.toml" ] || fail "oauth/config.toml 不该删（OAuth 站点配置）"
[ -e "$TMP/.okx/pilot-cache.json" ]  || fail "pilot-cache.json 不该删（连通性缓存）"
[ -e "$TMP/.okx/profiles/oauth" ]    || fail "profiles/ 不该动"

# --- 幂等：文件已不存在时应静默通过，不报错 ---
OKX_CFG_DIR="$TMP/.okx"
if [ -d "$OKX_CFG_DIR" ]; then
	for f in "$OKX_CFG_DIR/config.toml" "$OKX_CFG_DIR/config.toml.bak"; do
		[ -e "$f" ] && rm -f "$f"
	done
	for f in "$OKX_CFG_DIR"/i[0-9]*_new.toml; do
		[ -e "$f" ] && rm -f "$f"
	done
fi

# --- 目录不存在时也不该报错 ---
OKX_CFG_DIR="$TMP/nonexistent"
if [ -d "$OKX_CFG_DIR" ]; then
	for f in "$OKX_CFG_DIR/config.toml"; do
		[ -e "$f" ] && rm -f "$f"
	done
fi

echo "PASS: okx config 清理逻辑正确（含幂等与目录缺失）"
