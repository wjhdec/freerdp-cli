package rdp

import (
	"fmt"
	"strings"
)

// ExplainExit turns a FreeRDP exit code and stderr tail into a short,
// actionable Chinese message.
func ExplainExit(code int, stderr string) string {
	low := strings.ToLower(stderr)

	switch {
	case strings.Contains(low, "errconnect_proxy") || strings.Contains(low, "proxy") && strings.Contains(low, "fail"):
		return "代理连接失败：请检查代理地址、端口与凭据"
	case strings.Contains(low, "errconnect_connect_transport_failed"),
		strings.Contains(low, "connection failure"),
		strings.Contains(low, "unable to connect"):
		return "无法连接到目标主机：请检查地址、端口、防火墙或代理"
	case strings.Contains(low, "logon_failure"),
		strings.Contains(low, "authentication failed"),
		strings.Contains(low, "errconnect_authentication_failed"):
		return "身份验证失败：请检查用户名、密码与域"
	case strings.Contains(low, "credssp"),
		strings.Contains(low, "nla"),
		strings.Contains(low, "errconnect_security_nego_connect_failed"):
		return "NLA/CredSSP 协商失败：可尝试将安全模式改为 tls 或 rdp"
	case strings.Contains(low, "certificate"),
		strings.Contains(low, "tls"):
		return "证书或 TLS 校验失败：可将证书策略改为 ignore 或 tofu"
	case strings.Contains(low, "dns"),
		strings.Contains(low, "name resolution"),
		strings.Contains(low, "getaddrinfo"):
		return "域名解析失败：请检查主机名或 DNS 设置"
	case strings.Contains(low, "timeout"):
		return "连接超时：请检查网络、代理或在高级设置中加大超时时间"
	}

	if code == 0 {
		return ""
	}
	tail := lastMeaningfulLine(stderr)
	if tail != "" {
		return fmt.Sprintf("客户端退出（代码 %d）：%s", code, tail)
	}
	return fmt.Sprintf("客户端退出（代码 %d）", code)
}

func lastMeaningfulLine(stderr string) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if len(line) > 300 {
			line = line[:300] + "…"
		}
		return line
	}
	return ""
}
