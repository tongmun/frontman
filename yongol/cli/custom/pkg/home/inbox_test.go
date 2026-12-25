package home

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	tm "github.com/tangine/tangine/go/pkg/tangine"
	"github.com/tongmun/tongmun/go/pkg/tongmun"
)

const inboxUser = "user@example.com"

func request(id, email, title string) tongmun.Message {
	payload, _ := json.Marshal(map[string]string{"type": "decision_required", "recipient": email, "title": title})
	front := "front"
	return tongmun.Message{Publisher: "mdman", ID: id, Topic: "decision.requested", Kind: "report", Recipient: &front, Payload: payload}
}

// memoryDecisions는 메모리의 저장소다. broken이면 모든 일이 실패한다.
type memoryDecisions struct {
	mu     sync.Mutex
	rows   []decision
	broken bool
	closed bool
}

func (s *memoryDecisions) fail(broken bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.broken = broken
}

func (s *memoryDecisions) state() error {
	if s.broken || s.closed {
		return errors.New("secret-dsn")
	}
	return nil
}

func (s *memoryDecisions) prepare(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state()
}

func (s *memoryDecisions) has(service, id string) bool {
	return slices.ContainsFunc(s.rows, func(d decision) bool { return d.service == service && d.id == id })
}

func (s *memoryDecisions) save(_ context.Context, d decision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.state(); err != nil {
		return err
	}
	if !s.has(d.service, d.id) {
		s.rows = append([]decision{d}, s.rows...)
	}
	return nil
}

func (s *memoryDecisions) list(_ context.Context, email string, allowed []string) ([]decision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.state(); err != nil {
		return nil, err
	}
	var out []decision
	for _, d := range s.rows {
		if d.email == email && slices.Contains(allowed, d.service) {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *memoryDecisions) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
}

// broker는 확인할 때까지 같은 메시지를 다시 보내는 MsgMan이다.
type broker struct {
	mu      sync.Mutex
	store   *memoryDecisions
	queue   []tongmun.Message
	acked   []string
	unsaved []string // 저장하기 전에 확인한 것
	dials   int
	down    bool
	loseAck int // 이만큼의 확인은 잃고 연결을 끊는다
	line    chan struct{}
}

func (b *broker) dial(context.Context) (decisionFeed, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dials++
	if b.down {
		return nil, errors.New("접속 실패")
	}
	b.line = make(chan struct{})
	return &feed{b: b, line: b.line}, nil
}

func (b *broker) cut(down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = down
	close(b.line)
}

func (b *broker) push(ms ...tongmun.Message) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.queue = append(b.queue, ms...)
}

type feed struct {
	b    *broker
	line chan struct{}
}

func (f *feed) Receive(ctx context.Context) (tongmun.Message, error) {
	for {
		f.b.mu.Lock()
		if len(f.b.queue) > 0 {
			defer f.b.mu.Unlock()
			return f.b.queue[0], nil
		}
		f.b.mu.Unlock()
		select {
		case <-ctx.Done():
			return tongmun.Message{}, ctx.Err()
		case <-f.line:
			return tongmun.Message{}, errors.New("끊김")
		case <-time.After(time.Millisecond):
		}
	}
}

func (f *feed) Ack(_ context.Context, m tongmun.Message) error {
	f.b.mu.Lock()
	defer f.b.mu.Unlock()
	if f.b.loseAck > 0 {
		f.b.loseAck--
		return errors.New("끊김")
	}
	f.b.store.mu.Lock()
	if _, ok := readRequest(m); ok && !f.b.store.has(m.Publisher, m.ID) {
		f.b.unsaved = append(f.b.unsaved, m.ID)
	}
	f.b.store.mu.Unlock()
	f.b.queue = f.b.queue[1:]
	f.b.acked = append(f.b.acked, m.ID)
	return nil
}

func (f *feed) Close() error { return nil }

// open은 가짜 저장소와 MsgMan으로 수신함을 띄운다. synctest 안에서만 부른다.
func open(t *testing.T, b *broker) *decisionInbox {
	t.Helper()
	in := startInbox(t.Context(), b.store, b.dial)
	inbox.Store(in)
	t.Cleanup(func() { inbox.Store(nil) })
	return in
}

func ids(items []any) []string {
	out := []string{}
	for _, item := range items {
		out = append(out, item.(map[string]any)["id"].(string))
	}
	return out
}

func expect(t *testing.T, status string, want ...string) {
	t.Helper()
	items, got := readDecisions(t.Context(), inboxUser, []string{"mdman"})
	if items == nil || got != status || !slices.Equal(ids(items), want) {
		t.Fatalf("상태 %s, 목록 %v. 기대: %s, %v", got, items, status, want)
	}
}

func TestReadRequest(t *testing.T) {
	m := request("1", inboxUser, "배포를 승인하시겠습니까?")
	m.Payload = json.RawMessage(`{"type":"decision_required","recipient":"user@example.com","title":"배포","extra":{"a":1}}`)
	if d, ok := readRequest(m); !ok || d != (decision{"mdman", "1", inboxUser, "배포"}) {
		t.Fatalf("%v %v", d, ok)
	}
	other := "mdman"
	for name, change := range map[string]func(*tongmun.Message){
		"다른 주제":    func(m *tongmun.Message) { m.Topic = "decision.made" },
		"명령":       func(m *tongmun.Message) { m.Kind = "command" },
		"답신":       func(m *tongmun.Message) { m.ReplyTo = &tongmun.MessageRef{Publisher: "front", ID: "1"} },
		"수신자 없음":   func(m *tongmun.Message) { m.Recipient = nil },
		"다른 수신자":   func(m *tongmun.Message) { m.Recipient = &other },
		"서비스명 아님":  func(m *tongmun.Message) { m.Publisher = "Md_Man" },
		"예약된 이름":   func(m *tongmun.Message) { m.Publisher = "tongmun" },
		"ID에 NUL":  func(m *tongmun.Message) { m.ID = "a\x00b" },
		"긴 ID":     func(m *tongmun.Message) { m.ID = strings.Repeat("a", 257) },
		"공백 붙은 ID": func(m *tongmun.Message) { m.ID = " a" },
		"다른 종류": func(m *tongmun.Message) {
			m.Payload = json.RawMessage(`{"type":"report","recipient":"user@example.com","title":"t"}`)
		},
		"대문자 필드": func(m *tongmun.Message) {
			m.Payload = json.RawMessage(`{"Type":"decision_required","recipient":"user@example.com","title":"t"}`)
		},
		"전자우편 아님":   func(m *tongmun.Message) { m.Payload = request("1", "user", "t").Payload },
		"빈 제목":      func(m *tongmun.Message) { m.Payload = request("1", inboxUser, " ").Payload },
		"제목에 제어 문자": func(m *tongmun.Message) { m.Payload = request("1", inboxUser, "a\x00").Payload },
		"문자열 아닌 제목": func(m *tongmun.Message) {
			m.Payload = json.RawMessage(`{"type":"decision_required","recipient":"user@example.com","title":1}`)
		},
		"빈 payload": func(m *tongmun.Message) { m.Payload = json.RawMessage(`{}`) },
	} {
		m := request("1", inboxUser, "t")
		change(&m)
		if _, ok := readRequest(m); ok {
			t.Errorf("%s: 받았다", name)
		}
	}
}

func TestInboxDelivers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &broker{store: &memoryDecisions{}}
		in := open(t, b)
		hidden := request("hidden", inboxUser, "권한 밖")
		hidden.Publisher = "erp"
		b.push(request("1", inboxUser, "하나"), request("bad", inboxUser, ""), hidden,
			request("other", "other@example.com", "남의 것"), request("1", inboxUser, "하나"), request("2", inboxUser, "둘"))
		pass(time.Second)
		if len(b.acked) != 6 || len(b.unsaved) != 0 || b.dials != 1 {
			t.Fatalf("확인 %v, 저장 전 확인 %v, 접속 %d", b.acked, b.unsaved, b.dials)
		}
		expect(t, "connected", "2", "1")
		expect(t, "connected", "2", "1") // 읽어도 남는다
		items, _ := readDecisions(t.Context(), inboxUser, []string{"mdman"})
		want := map[string]any{"type": "decision_required", "service": "mdman", "topic": "decision.requested", "id": "2", "title": "둘"}
		if !reflect.DeepEqual(items[0], want) {
			t.Fatalf("%v", items[0])
		}
		if items, status := readDecisions(t.Context(), inboxUser, nil); items == nil || len(items) != 0 || status != "connected" {
			t.Fatalf("허용한 서비스가 없는데 %v %s", items, status)
		}
		in.close()
		if !b.store.closed {
			t.Fatal("저장소를 닫지 않았다")
		}
		expect(t, "unavailable")
	})
}

func TestInboxReconnects(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &broker{store: &memoryDecisions{}, loseAck: 1}
		in := open(t, b)
		defer in.close()
		b.push(request("1", inboxUser, "하나"))
		pass(5 * time.Second)
		// 확인을 잃으면 다시 받아 확인한다. 두 번 보이지 않는다.
		if b.dials != 2 || !slices.Equal(b.acked, []string{"1"}) {
			t.Fatalf("접속 %d, 확인 %v", b.dials, b.acked)
		}
		expect(t, "connected", "1")

		b.cut(true)
		pass(10 * time.Minute)
		expect(t, "disconnected", "1")
		if n := b.dials; n < 15 || n > 40 {
			t.Fatalf("10분 동안 %d번 접속했다", n)
		}
		b.mu.Lock()
		b.down = false
		b.mu.Unlock()
		b.push(request("2", inboxUser, "둘"))
		pass(inboxRetryMax + time.Second)
		expect(t, "connected", "2", "1")
	})
}

func TestInboxWaitsForStore(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := &broker{store: &memoryDecisions{broken: true}}
		in := open(t, b)
		defer in.close()
		b.push(request("1", inboxUser, "하나"))
		pass(time.Minute)
		expect(t, "unavailable")
		if b.dials != 0 || len(b.acked) != 0 {
			t.Fatalf("저장소 없이 접속 %d, 확인 %v", b.dials, b.acked)
		}
		b.store.fail(false)
		pass(inboxRetryMax + time.Second)
		expect(t, "connected", "1")

		// 붙어 있는 동안 저장소를 잃어도 확인하지 않고, 돌아오면 이어 받는다.
		b.store.fail(true)
		b.push(request("2", inboxUser, "둘"))
		pass(time.Minute)
		if !slices.Equal(b.acked, []string{"1"}) {
			t.Fatalf("저장하지 못한 것을 확인했다: %v", b.acked)
		}
		b.store.fail(false)
		pass(inboxRetryMax + time.Second)
		expect(t, "connected", "2", "1")
		if len(b.unsaved) != 0 {
			t.Fatalf("저장하기 전에 확인했다: %v", b.unsaved)
		}
	})
}

func TestOpenLegacy(t *testing.T) {
	t.Setenv("TONGMUN_CLIENT_URL", "")
	t.Setenv("PGDATABASE", "")
	if err := Open(tm.NewContext(), nil); err != nil {
		t.Fatal(err)
	}
	expect(t, "legacy")
	if err := Close(tm.NewContext(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRefusesSettings(t *testing.T) {
	good := map[string]string{
		"TONGMUN_CLIENT_URL": "wss://msgman.example:8443/ws", "TONGMUN_CLIENT_INSTANCE": "front",
		"TONGMUN_CLIENT_CA_FILE": "ca", "TONGMUN_CLIENT_CERT_FILE": "cert", "TONGMUN_CLIENT_KEY_FILE": "key", "PGDATABASE": "db",
	}
	set := func(t *testing.T) {
		for k, v := range good {
			t.Setenv(k, v)
		}
	}
	set(t)
	if err := checkInbox(good["TONGMUN_CLIENT_URL"]); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TONGMUN_CLIENT_INSTANCE", "")
	if err := checkInbox(good["TONGMUN_CLIENT_URL"]); err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{
		"TONGMUN_CLIENT_URL": "ws://127.0.0.1:8443/ws", "TONGMUN_CLIENT_INSTANCE": "secret-name",
		"TONGMUN_CLIENT_CA_FILE": "", "TONGMUN_CLIENT_CERT_FILE": "", "TONGMUN_CLIENT_KEY_FILE": "", "PGDATABASE": "",
	} {
		t.Run(name, func(t *testing.T) {
			set(t)
			t.Setenv(name, bad)
			err := Open(tm.NewContext(), nil)
			if err == nil || !strings.Contains(err.Error(), name) || (bad != "" && strings.Contains(err.Error(), bad)) {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestCheckInboxURL(t *testing.T) {
	for _, raw := range []string{
		"wss://msgman.example:8443/ws", "wss://127.0.0.1:1/ws", "wss://[::1]:65535/ws",
	} {
		if err := checkInboxURL(raw); err != nil {
			t.Errorf("%s: %v", raw, err)
		}
	}
	for name, raw := range map[string]string{
		"해석할 수 없음":     "wss://msgman.example:port/ws",
		"scheme 없음":    "msgman.example/ws",
		"https":        "https://msgman.example:8443/ws",
		"평문 ws":        "ws://msgman.example:8443/ws",
		"루프백의 평문 ws":   "ws://127.0.0.1:8443/ws",
		"사용자":          "wss://user@msgman.example:8443/ws",
		"사용자와 비밀번호":    "wss://user:secret@msgman.example:8443/ws",
		"빈 인증 정보":      "wss://@msgman.example:8443/ws",
		"query":        "wss://msgman.example:8443/ws?token=secret",
		"빈 query":      "wss://msgman.example:8443/ws?",
		"fragment":     "wss://msgman.example:8443/ws#secret",
		"빈 fragment":   "wss://msgman.example:8443/ws#",
		"호스트 없음":       "wss://:8443/ws",
		"포트 없음":        "wss://msgman.example/ws",
		"빈 포트":         "wss://msgman.example:/ws",
		"포트 0":         "wss://msgman.example:0/ws",
		"범위를 넘는 포트":    "wss://msgman.example:65536/ws",
		"경로 없음":        "wss://msgman.example:8443",
		"루트 경로":        "wss://msgman.example:8443/",
		"끝의 빗금":        "wss://msgman.example:8443/ws/",
		"브라우저용 경로":     "wss://msgman.example:8443/ws/tongmun",
		"퍼센트로 인코딩한 경로": "wss://msgman.example:8443/%77s",
	} {
		t.Run(name, func(t *testing.T) {
			err := checkInboxURL(raw)
			if err == nil || !strings.Contains(err.Error(), "TONGMUN_CLIENT_URL") {
				t.Fatalf("%v", err)
			}
			if strings.Contains(err.Error(), raw) || strings.Contains(err.Error(), "msgman.example") || strings.Contains(err.Error(), "secret") {
				t.Fatalf("오류에 값이 들어 있다: %v", err)
			}
		})
	}
}

// pass는 시간을 보내고 수신함이 멈춰 기다릴 때까지 둔다.
func pass(d time.Duration) {
	time.Sleep(d)
	synctest.Wait()
}
