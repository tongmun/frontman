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
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	service "github.com/tangine/tangstd/go/pkg/errors"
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
var page string

// 화면의 스크립트와 꾸밈은 page.html의 것만 돈다. 틀(frame) 안에서는 열리지 않는다.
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
		"; connect-src " + connect + "; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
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

// parseServices는 약속한 세 필드만 있는 목록을 받는다. 다른 필드가 섞이면 걸러 내지 않고 거절한다.
func parseServices(encoded string) ([]any, bool) {
	data, err := unpadded.DecodeString(encoded)
	if err != nil || !utf8.Valid(data) {
		return nil, false
	}
	var items []map[string]string
	if json.Unmarshal(data, &items) != nil || items == nil {
		return nil, false
	}
	services, seen := make([]any, 0, len(items)), map[string]bool{}
	for _, item := range items {
		name, title, group := item["name"], item["title"], item["group"]
		if len(item) != 3 || !serviceName.MatchString(name) || reservedNames[name] || seen[name] || !validTitle(title) ||
			(group != "MAN" && group != "APP" && group != "ADM") {
			return nil, false
		}
		seen[name] = true
		services = append(services, map[string]any{"name": name, "title": title, "group": group})
	}
	return services, true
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

// Page는 첫 화면과 그 화면의 콘텐츠 보안 정책을 낸다.
func Page(c tm.Context, b tm.Backing) error {
	r, _ := tm.GoContext(c).Value(gin.ContextRequestKey).(*http.Request)
	if r == nil {
		return errors.New("HTTP 요청이 없습니다")
	}
	if err := b.Set(c, "content", page); err != nil {
		return err
	}
	return b.Set(c, "policy", policy(r.Host))
}

// Funcs는 TANGDOWN 문서가 부르는 함수다.
var Funcs = tm.Registry{
	"Admit": {Fn: Admit, Usage: "in: {email: string, services: string}\nout: {email: string, services: any}\n"},
	"Page":  {Fn: Page, Usage: "in: {}\nout: {content: string, policy: string}\n"},
}
