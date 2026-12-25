package home

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"github.com/tongmun/tongmun/go/pkg/tongmun"
)

// 이 파일은 MsgMan에서 결정 요청을 직접 받아 보존하고 그 사람에게만 내준다.
// 인수(Ack)는 저장했다는 뜻일 뿐이다. 사람의 결정은 여기서 기록하지 않으며, 읽어도 지우지 않는다.

const (
	decisionTopic    = "decision.requested"
	decisionRequired = "decision_required"
	inboxInstance    = "front"
)

// MsgMan이 신규 발행을 판정한다. 기존 배달과 사용자별 권한은 계속 여기서 검사한다.
//
//go:embed subscriptions/decision.md
var decisionRule string

// readDecisions가 돌려주는 상태다.
const (
	inboxLegacy       = "legacy"       // MsgMan을 지정하지 않았다. 브라우저가 통문에서 직접 받는다
	inboxConnected    = "connected"    // MsgMan에 등록되어 있다
	inboxDisconnected = "disconnected" // 끊겨 있다. 저장한 것만 보인다
	inboxUnavailable  = "unavailable"  // 저장소를 읽지 못했다
)

const (
	inboxLimit    = 15 * time.Second // 접속, 저장, 확인 하나하나의 시한
	inboxReadTime = 5 * time.Second  // 화면의 조회 하나의 시한
	inboxRetryMin = time.Second
	inboxRetryMax = 30 * time.Second
	inboxMaxConns = 4 // 기본값은 노드의 CPU 수라 파드의 상한과 상관없이 커진다
	maxNameBytes  = 256
)

// 전자우편의 길이는 정해 둔 상한이 없다. btree는 긴 값을 거절하므로 hash 색인을 쓴다.
const inboxSchema = `
CREATE SCHEMA IF NOT EXISTS frontman;
CREATE TABLE IF NOT EXISTS frontman.decisions(
  service text NOT NULL,
  id text NOT NULL,
  email text NOT NULL,
  title text NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY(service, id)
);
CREATE INDEX IF NOT EXISTS decisions_email ON frontman.decisions USING hash (email);`

// decision은 저장하는 결정 요청 한 건이다. service와 id로 구분한다.
type decision struct{ service, id, email, title string }

// decisionStore는 결정 요청을 두는 곳이다. 실제로는 PostgreSQL이고, 단위 시험에서는 메모리로 바꿔 끼운다.
type decisionStore interface {
	prepare(ctx context.Context) error
	// save는 커밋한 뒤에만 nil을 돌려준다. 이미 있는 것은 그대로 둔다.
	save(ctx context.Context, d decision) error
	list(ctx context.Context, email string, allowed []string) ([]decision, error)
	close()
}

// decisionFeed는 등록을 마친 MsgMan 연결이다.
type decisionFeed interface {
	Receive(ctx context.Context) (tongmun.Message, error)
	Ack(ctx context.Context, m tongmun.Message) error
	Close() error
}

type decisionInbox struct {
	store     decisionStore
	dial      func(ctx context.Context) (decisionFeed, error)
	connected atomic.Bool
	stop      context.CancelFunc
	done      chan struct{}
}

// inbox는 지금 도는 수신함이다. nil이면 MsgMan을 지정하지 않은 것이다.
// 닫은 뒤에도 남겨, 종료 중의 조회가 legacy로 보이지 않게 한다.
var inbox atomic.Pointer[decisionInbox]

// Open은 웹 등록 관측과 결정 요청 수신을 독립적으로 시작한다.
// 틀린 설정은 바로 알린다. DB나 MsgMan에 닿지 못하는 것은 뒤에서 다시 시도한다.
func Open(c tm.Context, _ tm.Backing) error {
	ctx := tm.GoContext(c)
	raw := os.Getenv("TONGMUN_CLIENT_URL")
	if raw == "" {
		inbox.Store(nil)
		return startWeb(ctx)
	}
	if err := checkInbox(raw); err != nil {
		return err
	}
	store, err := openDecisions(ctx)
	if err != nil {
		return err
	}
	if err := startWeb(ctx); err != nil {
		store.close()
		return err
	}
	inbox.Store(startInbox(ctx, store, dialMsgMan))
	return nil
}

// Close는 받기를 멈추고 기다린 뒤 저장소를 닫는다. 저장하지 못한 것은 확인하지 않았으므로 다시 온다.
func Close(tm.Context, tm.Backing) error {
	if o := observer.Swap(nil); o != nil {
		o.stop()
		<-o.done
	}
	if in := inbox.Load(); in != nil {
		in.close()
	}
	return nil
}

// checkInbox는 MsgMan 설정을 본다. 오류에는 값을 넣지 않는다.
func checkInbox(raw string) error {
	if err := checkInboxURL(raw); err != nil {
		return err
	}
	if name := os.Getenv("TONGMUN_CLIENT_INSTANCE"); name != "" && name != inboxInstance {
		return errors.New("TONGMUN_CLIENT_INSTANCE는 front여야 합니다")
	}
	for _, name := range []string{"TONGMUN_CLIENT_CA_FILE", "TONGMUN_CLIENT_CERT_FILE", "TONGMUN_CLIENT_KEY_FILE", "PGDATABASE"} {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s를 지정하세요", name)
		}
	}
	return nil
}

// checkInboxURL은 통문 클라이언트의 주소 규칙을 따르되 루프백의 평문 ws도 받지 않는다.
// 여기서 거르지 않으면 접속할 때마다 거절되어 시작 오류가 아니라 끝없는 재시도가 된다.
func checkInboxURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("TONGMUN_CLIENT_URL을 해석할 수 없습니다")
	}
	if u.Scheme != "wss" {
		return errors.New("TONGMUN_CLIENT_URL은 wss 주소여야 합니다")
	}
	if u.User != nil || strings.ContainsAny(raw, "?#") {
		return errors.New("TONGMUN_CLIENT_URL에 인증 정보, query, fragment를 넣을 수 없습니다")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || u.Hostname() == "" || u.Path != "/ws" || u.RawPath != "" {
		return errors.New("TONGMUN_CLIENT_URL은 wss://host:port/ws 꼴이어야 합니다")
	}
	return nil
}

func startInbox(ctx context.Context, store decisionStore, dial func(context.Context) (decisionFeed, error)) *decisionInbox {
	ctx, stop := context.WithCancel(ctx)
	in := &decisionInbox{store: store, dial: dial, stop: stop, done: make(chan struct{})}
	go func() {
		defer close(in.done)
		in.run(ctx)
	}()
	return in
}

func (in *decisionInbox) close() {
	in.stop()
	<-in.done
	in.store.close()
}

// run은 끊길 때마다 간격을 늘려 다시 붙는다. 한동안 이어진 연결이 끊긴 것이면 처음 간격으로 돌아간다.
func (in *decisionInbox) run(ctx context.Context) {
	wait := inboxRetryMin
	for ctx.Err() == nil {
		began := time.Now()
		err := in.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(began) > inboxRetryMax {
			wait = inboxRetryMin
		}
		log.Printf("결정 요청 수신: %v. %v 뒤 다시 합니다", err, wait)
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, inboxRetryMax)
	}
}

// session은 연결 하나가 끝날 때까지 받는다. 저장할 곳을 갖추기 전에는 붙지 않는다.
// 저장이나 확인에 실패하면 연결을 버린다. 확인하지 않은 배달은 다시 붙으면 MsgMan이 다시 보낸다.
func (in *decisionInbox) session(ctx context.Context) error {
	if err := limited(ctx, in.store.prepare); err != nil {
		return errors.New("저장소를 준비하지 못했습니다")
	}
	var feed decisionFeed
	if err := limited(ctx, func(ctx context.Context) (err error) {
		feed, err = in.dial(ctx)
		return err
	}); err != nil {
		return err
	}
	defer feed.Close()
	in.connected.Store(true)
	defer in.connected.Store(false)
	for {
		m, err := feed.Receive(ctx)
		if err != nil {
			return fmt.Errorf("연결이 끊겼습니다: %w", err)
		}
		if d, ok := readRequest(m); !ok {
			// 다시 받아도 같으므로 확인해서 뒤의 메시지를 막지 않게 한다.
			log.Print("결정 요청 수신: 계약에 맞지 않는 메시지를 버렸습니다")
		} else if limited(ctx, func(ctx context.Context) error { return in.store.save(ctx, d) }) != nil {
			// DB의 오류에는 접속 정보나 자료가 섞일 수 있어 옮기지 않는다.
			return errors.New("저장하지 못했습니다")
		}
		if err := limited(ctx, func(ctx context.Context) error { return feed.Ack(ctx, m) }); err != nil {
			return fmt.Errorf("확인하지 못했습니다: %w", err)
		}
	}
}

func limited(ctx context.Context, do func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, inboxLimit)
	defer cancel()
	return do(ctx)
}

// readRequest는 계약에 맞는 결정 요청만 받는다. 답과 명령, front를 지정하지 않은 것은 받지 않는다.
func readRequest(m tongmun.Message) (decision, bool) {
	if m.Topic != decisionTopic || m.Kind != "report" || m.ReplyTo != nil || m.Recipient == nil || *m.Recipient != inboxInstance ||
		!serviceName.MatchString(m.Publisher) || reservedNames[m.Publisher] || !validID(m.ID) {
		return decision{}, false
	}
	// 구조체로 읽으면 대소문자가 다른 필드도 받아들인다.
	var payload map[string]json.RawMessage
	if json.Unmarshal(m.Payload, &payload) != nil {
		return decision{}, false
	}
	text := func(name string) (s string) {
		if json.Unmarshal(payload[name], &s) != nil {
			return ""
		}
		return s
	}
	d := decision{service: m.Publisher, id: m.ID, email: text("recipient"), title: text("title")}
	return d, text("type") == decisionRequired && validEmail(d.email) && validTitle(d.title)
}

// validID는 메시지 계약의 식별자 꼴이다. 저장할 수 없는 값이 뒤의 메시지를 막지 않게 한다.
func validID(s string) bool {
	return s != "" && len(s) <= maxNameBytes && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\x00\n\r")
}

// readDecisions는 그 사람에게 온 결정 요청을 새것부터 돌려준다. allowed에 있는 서비스의 것만 고른다.
func readDecisions(ctx context.Context, email string, allowed []string) ([]any, string) {
	in := inbox.Load()
	if in == nil {
		return []any{}, inboxLegacy
	}
	ctx, cancel := context.WithTimeout(ctx, inboxReadTime)
	defer cancel()
	list, err := in.store.list(ctx, email, allowed)
	if err != nil {
		return []any{}, inboxUnavailable
	}
	out := make([]any, 0, len(list))
	for _, d := range list {
		out = append(out, map[string]any{
			"type": decisionRequired, "service": d.service, "topic": decisionTopic, "id": d.id, "title": d.title,
		})
	}
	if in.connected.Load() {
		return out, inboxConnected
	}
	return out, inboxDisconnected
}

// dialMsgMan은 접속할 때마다 인증서를 다시 읽어 갱신된 것을 쓴다. 오류에는 경로와 내용을 넣지 않는다.
func dialMsgMan(ctx context.Context) (decisionFeed, error) {
	ca, err := os.ReadFile(os.Getenv("TONGMUN_CLIENT_CA_FILE"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		return nil, errors.New("MsgMan 서버 CA를 읽지 못했습니다")
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv("TONGMUN_CLIENT_CERT_FILE"), os.Getenv("TONGMUN_CLIENT_KEY_FILE"))
	if err != nil {
		return nil, errors.New("MsgMan 클라이언트 인증서를 읽지 못했습니다")
	}
	client, err := tongmun.Connect(ctx, tongmun.Config{
		URL: os.Getenv("TONGMUN_CLIENT_URL"), Instance: inboxInstance,
		Subscribe:         []string{decisionTopic},
		SubscriptionRules: []tongmun.SubscriptionRule{{Topic: decisionTopic, Tangdown: decisionRule}},
		RootCAs:           roots, ClientCertificate: &cert,
	})
	if err != nil {
		return nil, fmt.Errorf("MsgMan에 접속하지 못했습니다: %w", err)
	}
	return client, nil
}

// pgDecisions는 PG* 환경변수가 가리키는 PostgreSQL이다.
type pgDecisions struct{ db *pgxpool.Pool }

// openDecisions는 설정만 본다. 접속은 처음 쓸 때 한다.
func openDecisions(ctx context.Context) (*pgDecisions, error) {
	config, err := pgxpool.ParseConfig("")
	if err != nil {
		return nil, errors.New("PostgreSQL 설정을 확인하세요")
	}
	config.MaxConns = inboxMaxConns
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("PostgreSQL 설정을 확인하세요")
	}
	return &pgDecisions{db}, nil
}

func (s *pgDecisions) prepare(ctx context.Context) error {
	_, err := s.db.Exec(ctx, inboxSchema)
	return err
}

func (s *pgDecisions) save(ctx context.Context, d decision) error {
	_, err := s.db.Exec(ctx, `INSERT INTO frontman.decisions(service, id, email, title) VALUES($1,$2,$3,$4)
 ON CONFLICT (service, id) DO NOTHING`, d.service, d.id, d.email, d.title)
	return err
}

func (s *pgDecisions) list(ctx context.Context, email string, allowed []string) ([]decision, error) {
	rows, err := s.db.Query(ctx, `SELECT service, id, email, title FROM frontman.decisions
 WHERE email=$1 AND service=ANY($2::text[]) ORDER BY received_at DESC, service, id`, email, allowed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []decision
	for rows.Next() {
		var d decision
		if err := rows.Scan(&d.service, &d.id, &d.email, &d.title); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *pgDecisions) close() { s.db.Close() }
