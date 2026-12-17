package engine

import (
	"regexp"
	"strings"
)

// OS 指纹识别：基于服务 banner 里泄露的 OS 线索（SSH 版本串、SMTP/FTP 系统标识等）。
// 纯文本特征匹配，零探测成本；无法识别时返回空串，前端显示「—」。
// 说明：基于 TCP/IP 栈特征（TTL/窗口）的 OS 检测在 Windows 需原始套接字权限，
// 便携性差，故采用 banner 线索这一稳妥口径。

var osRules = []struct {
	name string
	re   *regexp.Regexp
}{
	{"Ubuntu", regexp.MustCompile(`(?i)ubuntu`)},
	{"Debian", regexp.MustCompile(`(?i)debian`)},
	{"CentOS", regexp.MustCompile(`(?i)centos`)},
	{"Red Hat", regexp.MustCompile(`(?i)red[ -]?hat|rhel`)},
	{"Fedora", regexp.MustCompile(`(?i)fedora`)},
	{"Alpine", regexp.MustCompile(`(?i)alpine`)},
	{"Windows", regexp.MustCompile(`(?i)windows|win32|win64|microsoft`)},
	{"FreeBSD", regexp.MustCompile(`(?i)freebsd`)},
	{"macOS", regexp.MustCompile(`(?i)macos|darwin|mac os x`)},
	{"Android", regexp.MustCompile(`(?i)android`)},
	{"OpenWrt", regexp.MustCompile(`(?i)openwrt`)},
	{"Synology", regexp.MustCompile(`(?i)synology`)},
}

// detectOS 从 banner 文本推断操作系统。返回如 "Ubuntu"，无法识别返回 ""。
func detectOS(banner string) string {
	if strings.TrimSpace(banner) == "" {
		return ""
	}
	for _, rule := range osRules {
		if rule.re.MatchString(banner) {
			return rule.name
		}
	}
	return ""
}
