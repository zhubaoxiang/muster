package main

import (
	"strconv"
	"strings"
	"time"
)

func timeNowUnixMilli() int64 {
	return time.Now().UnixMilli()
}

// parsePortList 解析端口文本：支持单个端口、范围（8000-8100）与逗号/空白分隔，
// 非法项忽略。用于把设置里的默认端口转成 ScanRequest.Ports（空表示交给引擎默认）。
func parsePortList(text string) []int {
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return r == ',' || r == '，' || r == ';' || r == '；' || r == ' ' || r == '\t' || r == '\n'
	})
	seen := map[int]bool{}
	var out []int
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		if a, b, ok := strings.Cut(tok, "-"); ok {
			from, err1 := strconv.Atoi(strings.TrimSpace(a))
			to, err2 := strconv.Atoi(strings.TrimSpace(b))
			if err1 != nil || err2 != nil {
				continue
			}
			if from > to {
				from, to = to, from
			}
			if from < 1 {
				from = 1
			}
			if to > 65535 {
				to = 65535
			}
			for p := from; p <= to && len(out) < 65535; p++ {
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
			continue
		}
		p, err := strconv.Atoi(tok)
		if err != nil || p < 1 || p > 65535 || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}
