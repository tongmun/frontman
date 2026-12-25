package home

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestWebServices(t *testing.T) {
	const token = "bc2de3d1-54c8-4833-8cd3-04760e205df1"
	const body = `[{"name":"trman","group":"MAN","title":"TRMan"},{"name":"demo","group":"MAN","title":"Demo","subscribe":["decision.requested"],"webToken":"` + token + `"}]`
	old := appliedWeb.Swap(nil)
	defer appliedWeb.Store(old)
	check := func(input string, n int) {
		t.Helper()
		services, ok := parseServices(pack(input))
		data, err := json.Marshal(services)
		if !ok || err != nil || len(services) != n || strings.Contains(string(data), "webToken") || strings.Contains(string(data), token) {
			t.Fatal("등록 목록 불일치", string(data))
		}
		list, _ := parseList(pack(input))
		if len(decisionServices(list)) != n-1 {
			t.Fatal("결정 요청 범위 불일치")
		}
	}
	check(body, 1)
	appliedWeb.Store(&webList{"demo": {token, time.Now().Add(time.Minute)}})
	check(body, 2)
	check(strings.ReplaceAll(body, `,"webToken":"`+token+`"`, ""), 1)
	check(strings.ReplaceAll(body, token, "aaaaaaaa-54c8-4833-8cd3-04760e205df1"), 1)
	check(strings.ReplaceAll(body, "demo", "other"), 1)
	check(`[{"name":"trman","group":"MAN","title":"TRMan"}]`, 1)
	if _, ok := parseList(pack(strings.ReplaceAll(body, token, ""))); ok {
		t.Fatal("빈 토큰")
	}
	appliedWeb.Store(&webList{"demo": {token, time.Now().Add(-time.Second)}})
	check(body, 1)
}
