package engine

import (
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
)

func TestParseBanner(t *testing.T) {
	cases := []struct {
		name string
		port int
		raw  string
		want []string
	}{
		{"OpenSSH 版本", 22, "SSH-2.0-OpenSSH_8.9p1 Ubuntu-4ubuntu0.5", []string{"OS:Ubuntu", "OpenSSH 8.9p1"}},
		{"SSH 通用实现", 22, "SSH-2.0-Dropbear_SVN1588", []string{"Dropbear_SVN1588 2.0"}},
		{"MySQL 握手", 3306, "8.0.32-0ubuntu0.22.04.1", []string{"OS:Ubuntu", "MySQL 8.0.32"}},
		{"MariaDB 握手", 3306, "10.11.2-MariaDB-1:10.11.2", []string{"MySQL 10.11.2"}},
		{"Redis INFO", 6379, "# Server\r\nredis_version:6.2.6\r\n", []string{"Redis 6.2.6"}},
		{"SMTP Postfix", 25, "220 mail.example.com ESMTP Postfix", []string{"Postfix"}},
		{"FTP vsftpd", 21, "220 (vsFTPd 3.0.3)", []string{"vsFTPd"}},
		{"nginx banner", 8080, "Server: nginx/1.24.0", []string{"nginx 1.24.0"}},
		{"可读文本兜底", 9999, "Hindsight Control Plane ready", []string{"Hindsight Control Plane ready"}},
		{"空 banner", 22, "", nil},
		{"二进制乱码剔除", 3306, "\x00\x01\x02\xff\xfe binary junk \x00", nil},
	}
	for _, c := range cases {
		got := parseBanner(c.port, c.raw)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: parseBanner(%d, %q) = %v, want %v", c.name, c.port, c.raw, got, c.want)
		}
	}
}

func TestDetectOS(t *testing.T) {
	cases := []struct{ banner, want string }{
		{"SSH-2.0-OpenSSH_8.9p1 Ubuntu-4ubuntu0.5", "Ubuntu"},
		{"220 mail ESMTP Postfix (Debian/GNU)", "Debian"},
		{"Microsoft FTP Service", "Windows"},
		{"SSH-2.0-OpenSSH_7.4 CentOS-7", "CentOS"},
		{"some unknown banner", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := detectOS(c.banner); got != c.want {
			t.Errorf("detectOS(%q) = %q, want %q", c.banner, got, c.want)
		}
	}
}

func TestParseBannerMoreVersions(t *testing.T) {
	cases := []struct {
		name string
		port int
		raw  string
		want string
	}{
		{"Memcached", 11211, "VERSION 1.6.9", "Memcached 1.6.9"},
		{"PostgreSQL", 5432, "PostgreSQL 14.2 on x86_64", "PostgreSQL 14.2"},
		{"Tomcat", 8080, "Apache Tomcat/9.0.65", "Tomcat 9.0.65"},
	}
	for _, c := range cases {
		got := parseBanner(c.port, c.raw)
		found := false
		for _, tag := range got {
			if tag == c.want {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: parseBanner(%d, %q) = %v, want contain %q", c.name, c.port, c.raw, got, c.want)
		}
	}
}

func TestSanitizeBanner(t *testing.T) {
	if got := sanitizeBanner("hello\r\n\tworld  ok"); got != "hello world ok" {
		t.Errorf("sanitizeBanner = %q, want 'hello world ok'", got)
	}
	long := strings.Repeat("a", 60)
	if got := sanitizeBanner(long); len(got) != 48 {
		t.Errorf("sanitizeBanner 截断长度 = %d, want 48", len(got))
	}
}

func TestGrabOne_RealSocket(t *testing.T) {
	// 本地 mock 服务：模拟 SSH 主动发送 banner
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("SSH-2.0-OpenSSH_9.2p1 Debian\r\n"))
	}()

	raw := grabOne(context.Background(), "127.0.0.1", port)
	tags := parseBanner(22, raw)
	found := false
	for _, tag := range tags {
		if tag == "OpenSSH 9.2p1" {
			found = true
		}
	}
	if !found {
		t.Errorf("grabOne+parseBanner = %v, want contain [OpenSSH 9.2p1]", tags)
	}
}

func TestGrabOne_ProbeForRedis(t *testing.T) {
	// 本地 mock：不主动发言，收到 INFO 命令后回版本
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	// grabOne 只对预置端口发探针；测试用随机端口，临时登记探针映射
	bannerProbe[port] = []byte("INFO\r\n")
	defer delete(bannerProbe, port)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 64)
		_, _ = conn.Read(buf)
		_, _ = conn.Write([]byte("# Server\r\nredis_version:7.0.5\r\n"))
	}()

	raw := grabOne(context.Background(), "127.0.0.1", port)
	tags := parseBanner(6379, raw)
	if len(tags) == 0 || tags[0] != "Redis 7.0.5" {
		t.Errorf("grabOne+parseBanner = %v (raw=%q), want [Redis 7.0.5]", tags, raw)
	}
}
