// Package home은 통문이 요청에 넣은 신원을 확인하고 첫 화면을 낸다.
package home

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	service "github.com/tangine/tangstd/go/pkg/errors"
	"github.com/tongmun/tongmun/go/pkg/ui"
)

// 통문만 넣는 헤더다. 통문은 브라우저가 보낸 같은 이름의 헤더를 버린다.
const (
	emailHeader    = "X-Tongmun-Email"
	servicesHeader = "X-Tongmun-Services"
)

var (
	// ^[a-z][a-z0-9-]{0,62}$ 가운데 -로 끝나지 않는 것이다.
	serviceName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// 통문과 FrontMan이 쓰는 경로의 첫 마디라 서비스의 이름이 될 수 없다.
	reservedNames = map[string]bool{"front": true, "api": true, "ws": true, "v1": true, "health": true, "tongmun": true}
	hostName      = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?$`)
	unpadded      = base64.RawURLEncoding.Strict()
)

//go:embed page.html
var pageTemplate string

var page = ui.Render(pageTemplate)

// 스크립트와 스타일 본문을 바꾸지 않아 두 화면의 CSP 해시는 같다.
var localPage = strings.Replace(page, `<html lang="ko">`, `<html lang="ko" data-local>`, 1)

func pageFor(r *http.Request) string {
	origins := r.Header.Values("X-Tongmun-Local-Origin")
	port, ok := strings.CutPrefix(r.Host, "localhost:")
	n, err := strconv.ParseUint(port, 10, 16)
	if ok && err == nil && n >= 1024 && port == strconv.FormatUint(n, 10) &&
		len(origins) == 1 && origins[0] == "http://"+r.Host {
		return localPage
	}
	return page
}

// 공통 UI와 첫 화면의 CSS를 합친 최종 응답을 기준으로 해시를 계산한다.
var scriptSource, styleSource = source("script"), source("style")

func source(tag string) string {
	_, rest, _ := strings.Cut(page, "<"+tag+">")
	body, _, _ := strings.Cut(rest, "</"+tag+">")
	sum := sha256.Sum256([]byte(body))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// policy는 화면의 콘텐츠 보안 정책이다. WebSocket은 같은 호스트의 통문에만 붙는다.
// host는 요청의 값이므로 호스트의 꼴일 때만 적는다.
func policy(host string) string {
	connect := "'self'"
	if hostName.MatchString(host) {
		connect += " wss://" + host + "/ws/tongmun"
	}
	return "default-src 'none'; script-src " + scriptSource + "; style-src " + styleSource +
		"; img-src data:; connect-src " + connect + "; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

// identity는 요청 하나의 사용자와 그 사람이 쓸 수 있는 서비스다.
// 명세가 넘긴 email과 list는 실제 요청에 하나씩만 있는 헤더의 값과 같아야 한다.
func identity(h http.Header, email, list string) (string, []any, bool) {
	emails, lists := h.Values(emailHeader), h.Values(servicesHeader)
	if len(emails) != 1 || len(lists) != 1 || emails[0] != email || lists[0] != list || !validEmail(email) {
		return "", nil, false
	}
	services, ok := parseServices(list)
	return email, services, ok
}

func validEmail(s string) bool {
	for i := range len(s) {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s
}

// listed는 목록의 서비스 하나다. subscribe는 권한을 가리는 데만 쓰고 화면에 내지 않는다.
type listed struct {
	name, title, group string
	subscribe          []string
}

// 동적 MAN은 통문이 위임한 등록 토큰과 현재 적용한 TRMan 등록이 일치해야 한다.
// 다른 필드가 섞이면 걸러 내지 않고 거절한다.
func parseList(encoded string) ([]listed, bool) {
	data, err := unpadded.DecodeString(encoded)
	if err != nil || !utf8.Valid(data) {
		return nil, false
	}
	var items []map[string]json.RawMessage
	if json.Unmarshal(data, &items) != nil || items == nil {
		return nil, false
	}
	list, seen := make([]listed, 0, len(items)), map[string]bool{}
	web := appliedWeb.Load()
	for _, item := range items {
		var s listed
		var token string
		fields := 3
		if raw, ok := item["webToken"]; ok {
			fields++
			if json.Unmarshal(raw, &token) != nil || !webUUID.MatchString(token) {
				return nil, false
			}
		}
		if raw, ok := item["subscribe"]; ok {
			fields++
			if s.subscribe, ok = parseTopics(raw); !ok {
				return nil, false
			}
		}
		for key, to := range map[string]*string{"name": &s.name, "title": &s.title, "group": &s.group} {
			if json.Unmarshal(item[key], to) != nil {
				return nil, false
			}
		}
		if len(item) != fields || !serviceName.MatchString(s.name) || reservedNames[s.name] || seen[s.name] || !validTitle(s.title) ||
			(s.group != "MAN" && s.group != "APP" && s.group != "ADM") || ((s.subscribe != nil || token != "") && s.group != "MAN") {
			return nil, false
		}
		seen[s.name] = true
		if web != nil && token == "" {
			if _, dynamic := (*web)[s.name]; dynamic {
				continue
			}
		}
		if token != "" && !web.matches(s.name, token) {
			continue
		}
		list = append(list, s)
	}
	return list, true
}

// parseTopics는 통문이 등록할 때와 같은 기준으로 주제의 배열을 읽는다. 빈 배열은 받고 null은 거절한다.
func parseTopics(raw json.RawMessage) ([]string, bool) {
	var topics []string
	if json.Unmarshal(raw, &topics) != nil || topics == nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, topic := range topics {
		if topic == "" || len(topic) > 256 || strings.TrimSpace(topic) != topic || strings.ContainsAny(topic, "\x00\n\r") || seen[topic] {
			return nil, false
		}
		seen[topic] = true
	}
	return topics, true
}

// parseServices는 화면에 낼 세 필드만 돌려준다.
func parseServices(encoded string) ([]any, bool) {
	list, ok := parseList(encoded)
	if !ok {
		return nil, false
	}
	services := make([]any, 0, len(list))
	for _, s := range list {
		services = append(services, map[string]any{"name": s.name, "title": s.title, "group": s.group})
	}
	return services, true
}

// decisionServices는 이 사용자가 결정 요청을 볼 수 있는 토문의 이름이다.
func decisionServices(list []listed) []string {
	allowed := []string{}
	for _, s := range list {
		if s.group == "MAN" && slices.Contains(s.subscribe, decisionTopic) {
			allowed = append(allowed, s.name)
		}
	}
	return allowed
}

func validTitle(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, unicode.IsControl)
}

// Admit은 통문이 넣은 신원을 확인한다. 거절도 저장되지 않게 no-store를 먼저 적는다.
func Admit(c tm.Context, b tm.Backing) error {
	gc, _ := tm.GoContext(c).Value(gin.ContextKey).(*gin.Context)
	if gc == nil {
		return errors.New("HTTP 요청이 없습니다")
	}
	gc.Header("Cache-Control", "no-store")
	emailInput, _ := b.Get(c, "email")
	listInput, _ := b.Get(c, "services")
	email, emailOK := emailInput.(string)
	list, listOK := listInput.(string)
	email, services, ok := identity(gc.Request.Header, email, list)
	if !emailOK || !listOK || !ok {
		return service.New(http.StatusUnauthorized, "unauthorized", "통문이 확인한 요청이 아닙니다")
	}
	if err := b.Set(c, "email", email); err != nil {
		return err
	}
	return b.Set(c, "services", services)
}

// Decisions는 Admit이 확인한 사용자의 결정 요청과 구독 상태를 읽는다. 홈 정보만 부른다.
// services는 Admit이 받은 것과 같은 헤더의 값이다. 구독 권한은 맥락에 남기지 않고 여기서만 읽는다.
func Decisions(c tm.Context, b tm.Backing) error {
	emailInput, _ := b.Get(c, "email")
	listInput, _ := b.Get(c, "services")
	email, emailOK := emailInput.(string)
	encoded, listOK := listInput.(string)
	list, ok := parseList(encoded)
	if !emailOK || !listOK || !ok || !validEmail(email) {
		return service.New(http.StatusUnauthorized, "unauthorized", "통문이 확인한 요청이 아닙니다")
	}
	decisions, status := readDecisions(tm.GoContext(c), email, decisionServices(list))
	if decisions == nil {
		decisions = []any{}
	}
	if err := b.Set(c, "decisions", decisions); err != nil {
		return err
	}
	return b.Set(c, "decision-status", status)
}

// Page는 첫 화면과 그 화면의 콘텐츠 보안 정책을 낸다.
func Page(c tm.Context, b tm.Backing) error {
	r, _ := tm.GoContext(c).Value(gin.ContextRequestKey).(*http.Request)
	if r == nil {
		return errors.New("HTTP 요청이 없습니다")
	}
	if err := b.Set(c, "content", pageFor(r)); err != nil {
		return err
	}
	return b.Set(c, "policy", policy(r.Host))
}

// Funcs는 TANGDOWN 문서가 부르는 함수다.
var Funcs = tm.Registry{
	"Admit":     {Fn: Admit, Usage: "in: {email: string, services: string}\nout: {email: string, services: any}\n"},
	"Decisions": {Fn: Decisions, Usage: "in: {email: string, services: string}\nout: {decisions: any, decision-status: string}\n"},
	"Page":      {Fn: Page, Usage: "in: {}\nout: {content: string, policy: string}\n"},
	"Open":      {Fn: Open, Usage: "in: {}\nout: {}\n"},
	"Close":     {Fn: Close, Usage: "in: {}\nout: {}\n"},
}
