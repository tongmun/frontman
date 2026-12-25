package home

import (
	"context"
	"errors"
	"log"
	"os"
	"regexp"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
)

// TRMan의 최신 승인 세대만 조회한다. 토큰은 서비스 등록과 위임 목록을
// 대조하는 식별자이며 그 자체로 사용자 권한을 부여하지 않는다.
type webLease struct {
	token string
	until time.Time
}
type webList map[string]webLease

var webUUID = regexp.MustCompile(`^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)
var appliedWeb atomic.Pointer[webList]

func (w *webList) matches(name, token string) bool {
	if w == nil {
		return false
	}
	lease, ok := (*w)[name]
	return ok && token == lease.token && time.Now().Before(lease.until)
}

// 만료는 DB 시각 기준 남은 시간을 조회 시작 시각부터 센다. 관측 실패나
// 이전 토큰 재사용으로 기한이 늘어나지 않도록 등록마다 다시 확인한다.
const webQuery = `SELECT name,token::text,generation,
 floor(extract(epoch from (expires_at-statement_timestamp()))*1000)::bigint,
 coalesce(gate_ready AND role_ready AND route_ready
 AND generation>0 AND name ~ '^[a-z]([a-z0-9-]{0,48}[a-z0-9])?$'
 AND name NOT IN ('front','frontman','api','ws','v1','health','trman','roleman','tongmun','msgman','postgres','registry','cert-manager','default')
 AND name NOT LIKE 'kube-%'
 AND version ~ '^[a-zA-Z0-9][a-zA-Z0-9._+-]{0,62}$'
 AND digest ~ '^sha256:[0-9a-f]{64}$'
 AND web->>'openapi_sha256' ~ '^sha256:[0-9a-f]{64}$'
 AND web->>'policy_sha256' ~ '^sha256:[0-9a-f]{64}$'
 AND jsonb_typeof(web->'port')='number'
 AND CASE WHEN web->>'port' ~ '^[1-9][0-9]{0,4}$' THEN (web->>'port')::int<=65535 ELSE false END
 AND path='/'||name||'/' AND api_path='/api/'||name||'/'
 AND service=name||'.'||name||'.svc',false)
 FROM trman.web_desired`

const webAck = `INSERT INTO trman.web_receipts(name,token,confirmed)
 SELECT name,token,$3 FROM trman.web_desired WHERE name=$1 AND token=$2::uuid
 AND generation=$4 AND expires_at>clock_timestamp()
 AND (NOT $3 OR (gate_ready AND role_ready AND route_ready))
 ON CONFLICT(name,observer) DO UPDATE SET token=excluded.token,confirmed=excluded.confirmed`

func refreshWeb(ctx context.Context, db *pgx.Conn) error {
	start := time.Now()
	rows, err := db.Query(ctx, webQuery)
	if err != nil {
		return err
	}
	defer rows.Close()
	next := webList{}
	type observation struct {
		token      string
		generation int64
	}
	observed := map[string]observation{}
	for rows.Next() {
		var name, token string
		var remaining, generation int64
		var ready bool
		if err := rows.Scan(&name, &token, &generation, &remaining, &ready); err != nil {
			return err
		}
		observed[name] = observation{token, generation}
		if ready && remaining > 0 && remaining <= 55000 {
			next[name] = webLease{token, start.Add(time.Duration(remaining) * time.Millisecond)}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// 목록에 실제 반영하고 나서 본인 행만 확인한다.
	appliedWeb.Store(&next)
	for name, receipt := range observed {
		result, err := db.Exec(ctx, webAck, name, receipt.token, next.matches(name, receipt.token), receipt.generation)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return errors.New("웹 등록이 변경되었습니다")
		}
	}
	return nil
}

type webObserver struct {
	stop context.CancelFunc
	done chan struct{}
}

var observer atomic.Pointer[webObserver]

func startWeb(ctx context.Context) error {
	if _, err := os.Stat("/run/trman/pgpass"); os.IsNotExist(err) {
		return nil
	}
	config, err := pgx.ParseConfig("host=postgres.postgres.svc port=5432 dbname=tongmun user=trman_web_frontman sslmode=verify-full sslrootcert=/run/trman/ca.crt passfile=/run/trman/pgpass")
	if err != nil || config.Password == "" {
		return errors.New("TRMan 관측 연결 설정을 확인하세요")
	}
	ctx, cancel := context.WithCancel(ctx)
	o := &webObserver{cancel, make(chan struct{})}
	observer.Store(o)
	go func() {
		defer close(o.done)
		defer appliedWeb.Store(nil)
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		last := -1
		for ctx.Err() == nil {
			check, stop := context.WithTimeout(ctx, 5*time.Second)
			db, err := pgx.ConnectConfig(check, config)
			if err == nil {
				err = refreshWeb(check, db)
				db.Close(check)
			}
			stop()
			if err != nil {
				appliedWeb.Store(nil)
				if last != -2 && ctx.Err() == nil {
					log.Print("TRMan 웹 등록 관측 실패")
				}
				last = -2
			} else if n := len(*appliedWeb.Load()); n != last {
				log.Printf("TRMan 웹 등록 관측 완료 %d건", n)
				last = n
			}
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return nil
}
