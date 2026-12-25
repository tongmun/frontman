package home

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	service "github.com/tangine/tangstd/go/pkg/errors"
)

func pack(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func headers(email, services string) http.Header {
	return http.Header{emailHeader: {email}, servicesHeader: {services}}
}

func TestFuncs(t *testing.T) {
	if err := Funcs.Check("."); err != nil {
		t.Fatal(err)
	}
}

func TestIdentityAccepts(t *testing.T) {
	for in, want := range map[string]string{
		`[]`: `[]`,
		`[{"name":"mdman","title":"문서","group":"MAN"},{"name":"erp-2","title":"임대 관리","group":"APP"},{"name":"shop","title":"Shop","group":"ADM"}]`: `[{"group":"MAN","name":"mdman","title":"문서"},{"group":"APP","name":"erp-2","title":"임대 관리"},{"group":"ADM","name":"shop","title":"Shop"}]`,
	} {
		email, services, ok := identity(headers("user@example.com", pack(in)), "user@example.com", pack(in))
		got, err := json.Marshal(services)
		if !ok || err != nil || email != "user@example.com" || string(got) != want {
			t.Errorf("%s: %v %q %s %v", in, ok, email, got, err)
		}
	}
}

func TestIdentityRefuses(t *testing.T) {
	const email = "user@example.com"
	item := func(s string) http.Header { return headers(email, pack(s)) }
	for name, h := range map[string]http.Header{
		"헤더 없음":      {},
		"전자우편 없음":    {servicesHeader: {pack(`[]`)}},
		"목록 없음":      {emailHeader: {email}},
		"전자우편 둘":     {emailHeader: {email, email}, servicesHeader: {pack(`[]`)}},
		"목록 둘":       {emailHeader: {email}, servicesHeader: {pack(`[]`), pack(`[]`)}},
		"빈 전자우편":     headers("", pack(`[]`)),
		"ASCII 아님":   headers("사람@example.com", pack(`[]`)),
		"전자우편을 이어 씀": headers("a@example.com,b@example.com", pack(`[]`)),
		"이름 붙은 전자우편": headers("A <a@example.com>", pack(`[]`)),
		"전자우편 꼴 아님":  headers("user", pack(`[]`)),
		"빈 목록 값":     headers(email, ""),
		"채움 문자":      headers(email, base64.URLEncoding.EncodeToString([]byte(`[]`))),
		"base64 아님":  headers(email, "[]"),
		"남는 비트":      headers(email, "W11"),
		"JSON 아님":    item(`[`),
		"null":       item(`null`),
		"객체":         item(`{}`),
		"뒤에 붙은 값":    item(`[][]`),
		"UTF-8 아님":   item("[{\"name\":\"a\",\"title\":\"\xff\",\"group\":\"MAN\"}]"),
		"null 원소":    item(`[null]`),
		"필드 빠짐":      item(`[{"name":"a","title":"A"}]`),
		"목적지가 섞임":    item(`[{"name":"a","title":"A","group":"MAN","url":"http://10.0.0.1"}]`),
		"필드 대문자":     item(`[{"Name":"a","title":"A","group":"MAN"}]`),
		"문자열 아님":     item(`[{"name":1,"title":"A","group":"MAN"}]`),
		"이름 대문자":     item(`[{"name":"A","title":"A","group":"MAN"}]`),
		"이름에 경로":     item(`[{"name":"a/b","title":"A","group":"MAN"}]`),
		"이름 뒤 줄바꿈":   item(`[{"name":"a\n","title":"A","group":"MAN"}]`),
		"빈 이름":       item(`[{"name":"","title":"A","group":"MAN"}]`),
		"빈 제목":       item(`[{"name":"a","title":" ","group":"MAN"}]`),
		"제목에 제어 문자":  item(`[{"name":"a","title":"A\u0000","group":"MAN"}]`),
		"모르는 탭":      item(`[{"name":"a","title":"A","group":"man"}]`),
		"같은 이름 둘":    item(`[{"name":"a","title":"A","group":"MAN"},{"name":"a","title":"B","group":"APP"}]`),
	} {
		if _, services, ok := identity(h, h.Get(emailHeader), h.Get(servicesHeader)); ok || services != nil {
			t.Errorf("%s: 받았다", name)
		}
	}
}

func TestServiceName(t *testing.T) {
	for name, want := range map[string]bool{
		"a":                                 true,
		"a1":                                true,
		"a-b":                               true,
		"a--b":                              true,
		"a" + strings.Repeat("b", 62):       true,
		"a" + strings.Repeat("b", 63):       false,
		"1a":                                false,
		"-a":                                false,
		"a-":                                false,
		"a" + strings.Repeat("b", 61) + "-": false,
		"front":                             false,
		"api":                               false,
		"ws":                                false,
		"v1":                                false,
		"health":                            false,
		"tongmun":                           false,
		"frontman":                          true,
		"v2":                                true,
	} {
		_, ok := parseServices(pack(`[{"name":"` + name + `","title":"A","group":"MAN"}]`))
		if ok != want {
			t.Errorf("%q: %v, 바라는 값 %v", name, ok, want)
		}
	}
}

type flow struct {
	context.Context
	*tm.MapContext
}

func TestAdmitRefusalIsNotStored(t *testing.T) {
	w := httptest.NewRecorder()
	gc, _ := gin.CreateTestContext(w)
	gc.Request = httptest.NewRequest(http.MethodGet, "/api/front/home", nil)
	var refused *service.ServiceError
	err := Admit(flow{gc, tm.NewContext()}, nil)
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized {
		t.Fatalf("거절하지 않았다: %v", err)
	}
	if v := w.Header().Get("Cache-Control"); v != "no-store" {
		t.Fatalf("Cache-Control: %q", v)
	}
}

func TestAdmitInputs(t *testing.T) {
	const email = "user@example.com"
	list := pack(`[{"name":"mdman","title":"문서","group":"MAN"}]`)
	for name, tc := range map[string]struct {
		h               http.Header
		email, services any
		want            bool
	}{
		"일치":        {headers(email, list), email, list, true},
		"전자우편 다름":   {headers(email, list), "other@example.com", list, false},
		"목록 다름":     {headers(email, list), email, pack(`[]`), false},
		"입력 없음":     {headers(email, list), nil, nil, false},
		"문자열 아님":    {headers(email, list), email, 1, false},
		"헤더 없음":     {http.Header{}, email, list, false},
		"전자우편 헤더 둘": {http.Header{emailHeader: {email, email}, servicesHeader: {list}}, email, list, false},
		"목록 헤더 둘":   {http.Header{emailHeader: {email}, servicesHeader: {list, list}}, email, list, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			gc, _ := gin.CreateTestContext(w)
			gc.Request = httptest.NewRequest(http.MethodGet, "/api/front/home", nil)
			gc.Request.Header = tc.h
			c := flow{gc, tm.NewContext()}
			err := Admit(c, tm.Backing{
				tm.InSpec{Name: "email", Value: tc.email},
				tm.InSpec{Name: "services", Value: tc.services},
				tm.OutSpec{Name: "email", Path: []string{"home", "email"}},
				tm.OutSpec{Name: "services", Path: []string{"home", "services"}},
			})
			home, stored := c.MapContext.Get("home")
			if v := w.Header().Get("Cache-Control"); v != "no-store" {
				t.Errorf("Cache-Control: %q", v)
			}
			if tc.want {
				got, _ := json.Marshal(home)
				if err != nil || string(got) != `{"email":"user@example.com","services":[{"group":"MAN","name":"mdman","title":"문서"}]}` {
					t.Fatalf("%v %s", err, got)
				}
				return
			}
			var refused *service.ServiceError
			if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized || stored {
				t.Fatalf("거절하지 않았다: %v %v", err, home)
			}
		})
	}
}

func TestPolicy(t *testing.T) {
	for host, connect := range map[string]string{
		"front.example.com":       "connect-src 'self' wss://front.example.com/ws/tongmun;",
		"127.0.0.1:8444":          "connect-src 'self' wss://127.0.0.1:8444/ws/tongmun;",
		"":                        "connect-src 'self';",
		"a.example; script-src *": "connect-src 'self';",
		"*.example.com":           "connect-src 'self';",
	} {
		p := policy(host)
		if !strings.Contains(p, connect) || !strings.Contains(p, "form-action 'self'") || strings.Contains(p, "script-src *") {
			t.Errorf("%q: %s", host, p)
		}
	}
}

// 정책은 속성 없는 script와 style 하나씩만 허락한다. 화면이 이 꼴을 벗어나면 브라우저가 막는다.
func TestPageFitsPolicy(t *testing.T) {
	for _, tag := range []string{"script", "style"} {
		if strings.Count(page, "<"+tag) != 1 || strings.Count(page, "<"+tag+">") != 1 {
			t.Errorf("속성 없는 <%s>가 정확히 하나가 아니다", tag)
		}
	}
	// 브라우저는 CRLF를 LF로 바꾼 뒤 해시를 센다.
	if strings.Contains(page, "\r") {
		t.Error("page.html에 CR이 있다")
	}
}
