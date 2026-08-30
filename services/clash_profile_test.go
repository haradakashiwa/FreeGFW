package services

import (
	"strings"
	"testing"
)

func testGeneratedConfig() map[string]interface{} {
	return map[string]interface{}{
		"port": 7890,
		"proxies": []map[string]interface{}{
			{"name": "美国LA", "type": "ss", "server": "154.44.6.252", "port": 1080, "cipher": "aes-256-gcm", "password": "secret"},
			{"name": "Auto", "type": "url-test", "server": "127.0.0.1", "port": 1},
		},
		"proxy-groups": []map[string]interface{}{
			{"name": "Proxy", "type": "select", "proxies": []string{"Auto", "美国LA"}},
		},
		"rules": []string{"MATCH,Proxy"},
	}
}

func TestMergeClashConfigSupportsChainAndUnknownFields(t *testing.T) {
	config, err := MergeClashConfig(`
mixed-port: 7892
proxies:
  - name: 住宅出口
    type: socks5
    server: 167.148.11.91
    port: 443
    username: user
    password: pass
    dialer-proxy: 美国LA
  - name: HTTP备用
    type: http
    server: 10.0.0.2
    port: 8080
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - 住宅出口
rules:
  - MATCH,Proxy
sniffer:
  enable: true
`, testGeneratedConfig())
	if err != nil {
		t.Fatalf("合并失败: %v", err)
	}
	if config["mixed-port"] != 7892 {
		t.Fatalf("普通顶层字段未覆盖")
	}
	if _, ok := config["sniffer"]; !ok {
		t.Fatalf("未知字段未保留")
	}
	effective, err := RenderClashConfig(config)
	if err != nil || !strings.Contains(string(effective), "住宅出口") {
		t.Fatalf("生效配置缺少链式节点: %v", err)
	}
}

func TestMergeClashConfigRejectsMissingDialer(t *testing.T) {
	_, err := MergeClashConfig(`proxies:
  - name: 住宅出口
    type: socks5
    server: 127.0.0.1
    port: 1080
    dialer-proxy: 不存在
`, testGeneratedConfig())
	if err == nil || !strings.Contains(err.Error(), "引用不存在") {
		t.Fatalf("应拒绝不存在的 dialer-proxy，实际错误: %v", err)
	}
}

func TestMergeClashConfigRejectsDialerCycle(t *testing.T) {
	_, err := MergeClashConfig(`proxies:
  - name: A
    type: socks5
    server: 127.0.0.1
    port: 1080
    dialer-proxy: B
  - name: B
    type: socks5
    server: 127.0.0.1
    port: 1081
    dialer-proxy: A
`, testGeneratedConfig())
	if err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("应拒绝级联循环，实际错误: %v", err)
	}
}

func TestMergeClashConfigRejectsGroupReference(t *testing.T) {
	_, err := MergeClashConfig(`proxy-groups:
  - name: Custom
    type: select
    proxies:
      - Unknown
`, testGeneratedConfig())
	if err == nil || !strings.Contains(err.Error(), "引用不存在") {
		t.Fatalf("应拒绝不存在的分组成员，实际错误: %v", err)
	}
}
