package main

import (
	"reflect"
	"testing"
)

func TestParsePortList(t *testing.T) {
	got := parsePortList("80, 443 8000-8002,abc,70000,443")
	want := []int{80, 443, 8000, 8001, 8002}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parsePortList = %v, want %v", got, want)
	}
	if len(parsePortList("")) != 0 {
		t.Fatal("空文本应返回空列表")
	}
	// 倒序范围也要能解析
	if !reflect.DeepEqual(parsePortList("5-3"), []int{3, 4, 5}) {
		t.Fatalf("倒序范围解析错误: %v", parsePortList("5-3"))
	}
}
