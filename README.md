# FrontMan

FrontMan은 [통문](https://github.com/tongmun/tongmun)이 확인한 사용자에게 그 사람이 쓸 수 있는 서비스를 보여 주는 첫 화면이다. 용골 명세(`yongol/`)에서 서버를 생성한다.

빌드하려면 `/`로 끝나는 경로(`/front/`)와 `auth.type: tongmun`을 지원하는 용골 개발판이 필요하다. 개발판도 버전을 `1.1.0`으로 표시하므로 버전 문자열로는 지원 여부를 구별할 수 없다.

운영 환경과 Google 실계정으로는 시험하지 않았다.

## 신뢰 경계

FrontMan은 통문만 부르는 내부 서버다. 로그인, 세션, 서비스별 접근 권한은 통문이 맡는다. 이 인증 위임은 용골 매니페스트에 `backend.auth.type: tongmun`으로 선언한다. FrontMan은 통문이 요청마다 넣는 두 헤더를 그대로 믿으며, **보낸 쪽이 통문인지는 스스로 확인하지 못한다. 통문 말고는 닿을 수 없는 곳에 두어야 한다.**

| 헤더 | 값 |
|---|---|
| `X-Tongmun-Email` | 사용자의 전자우편(ASCII) |
| `X-Tongmun-Services` | 그 사용자가 쓸 수 있는 서비스의 JSON 배열을 채움 문자 없는 base64url로 적은 것 |

통문은 브라우저가 보낸 같은 이름의 헤더를 버린다. FrontMan은 받은 두 헤더를 저장하지 않고 다른 곳에 묻지 않는다.

로그인 세션은 같은 출처로 보내는 form POST로 끝낸다. 용골 기본값인 `Referrer-Policy: no-referrer`에서는 이 요청의 `Origin`이 `null`이 되어 거절되므로, 매니페스트에 `backend.security_headers.referrer_policy: same-origin`을 선언한다.

## 경로

| 경로 | 응답 |
|---|---|
| `GET /`, `GET /front`, `GET /front/` | 첫 화면. 누구에게나 같은 HTML이고 사용자의 정보는 없다 |
| `GET /api/front/home` | 이 요청의 `email`과 `services`, 이 사용자에게 온 결정 요청 `decisions`와 그 수신 상태 `decisionStatus` |

계약은 [openapi.yaml](yongol/cli/api/openapi.yaml)에 있다. 서버를 띄우는 명령 `frontman serve`의 계약은 [opencli.yaml](yongol/cli/api/opencli.yaml)에 있다. 두 헤더는 네 작업 모두의 필수 매개변수다.

HTML은 통문의 로그인 화면처럼 용골 `custom/pkg`에 `go:embed`로 넣고 `response.File`로 응답한다. STML은 쓰지 않는다.

## 결정 요청

토문이 사람의 결정을 구하면 그 사람의 첫 화면에 보인다. 받는 길은 `TONGMUN_CLIENT_URL`로 정한다.

| 모드 | `TONGMUN_CLIENT_URL` | 받는 길 | 끊긴 동안의 요청 |
|---|---|---|---|
| 이전 단계 | 없음 | 브라우저가 이전 통문의 `/ws/tongmun`에 연결을 시도한다. 분리된 통문이 503으로 거절하면 미연결로 표시한다 | 복구하지 못한다 |
| 직접 | MsgMan의 내부 `wss` 주소 | 서버가 MsgMan을 상호 TLS로 직접 구독해 PostgreSQL에 보관한다. 브라우저는 통문을 거친 HTTPS로 조회만 한다 | 다시 접속하면 아직 확인하지 않은 배달을 받는다 |

### 직접 모드의 설정

| 환경변수 | 값 |
|---|---|
| `TONGMUN_CLIENT_URL` | MsgMan의 내부 `wss://…/ws` 주소. 통문의 주소가 아니다 |
| `TONGMUN_CLIENT_CA_FILE` | MsgMan 서버 인증서를 검증할 CA 파일의 경로 |
| `TONGMUN_CLIENT_CERT_FILE`, `TONGMUN_CLIENT_KEY_FILE` | `front`의 클라이언트 인증서와 개인 키 파일의 경로 |
| `PGHOST`, `PGDATABASE` 등 `PG*` | 결정 요청을 보관할 PostgreSQL. `PGDATABASE`는 필수다. 표는 `frontman.decisions`이고 서버가 없으면 만든다. 계정에 스키마를 만들 권한이 필요하다 |

필수 값이 없거나 주소가 `wss`가 아니면 서버가 뜨지 않는다. DB나 MsgMan에 닿지 못하면 서버는 떠 있고, 1초에서 30초까지 간격을 늘려 다시 시도한다.

인스턴스 이름은 `front`로 고정한다. `TONGMUN_CLIENT_INSTANCE`를 지정한다면 값은 `front`여야 한다. 같은 이름의 새 연결이 이전 연결을 끊으므로 수신 프로세스는 하나만 실행한다. MsgMan에 `front`의 승인과 `decision.requested` 구독 허가가 먼저 있어야 한다. **승인·등록되기 전에 발행된 요청은 나중에 등록해도 오지 않는다.**

### 발행 계약

아래에 모두 맞는 메시지만 결정 요청이다.

| 필드 | 값 |
|---|---|
| `publisher` | 통문에 등록한 MAN의 서비스 이름과 같은 인스턴스 이름 |
| `topic` | `decision.requested` |
| `kind` | `report` |
| `recipient` | `front` |
| `reply_to` | 없음 |
| `payload` | `{"type":"decision_required","recipient":"one@example.org","title":"배포를 승인하시겠습니까?"}` |

메시지의 `recipient`는 받을 토문이고 `payload.recipient`는 결정할 사람의 전자우편이다. 통문에 등록된 소문자 주소와 정확히 일치해야 한다.

두 모드의 발행 계약은 다르다. 통문의 `/ws/tongmun`은 메시지의 `recipient`가 지정된 발행을 알리지 않으므로, 이 계약으로 보낸 요청은 이전 단계 모드의 화면에 보이지 않는다. 모드를 바꿀 때 발행하는 토문도 함께 바꾼다.

### 인수와 보존

- DB에 커밋한 뒤에만 MsgMan에 인수를 확인(ACK)한다. 그 전에 끊기거나 멈추면 같은 요청이 다시 오고, 이미 보관한 것은 중복해 넣지 않는다.
- 발행 계약에 맞지 않는 메시지는 보관하지 않고 확인만 해서 버린다. 다시 받아도 결과가 같고 뒤의 요청을 막기 때문이다. 버린 사실만 로그에 남는다.
- **인수 확인은 FrontMan이 요청을 보관했다는 뜻일 뿐 사람이 결정했다는 뜻이 아니다.** 결정은 요청한 토문의 화면에서 하고, 그 결과는 그 토문이 기록한다.
- MsgMan은 확인하지 않은 원문을 `MSGMAN_UNACKED_FOR`(기본이자 최대 168시간)까지만 둔다. 그보다 오래 끊기면 그 사이의 요청은 복구하지 못한다.
- 보관한 요청을 지우거나 끝난 것으로 표시하는 기능은 없다. 사람이 결정한 뒤에도 목록에 남는다. 조회 건수 상한이 없어 저장량에 따라 홈 응답도 커진다.

### 조회

`GET /api/front/home`은 아래를 모두 만족하는 요청만 `decisions`에 담는다.

- `payload.recipient`가 이 요청의 `X-Tongmun-Email`과 같다.
- 발행한 MAN이 이 요청의 `X-Tongmun-Services`에 있다.
- 그 MAN의 `subscribe`에 `decision.requested`가 있다. 통문의 `TONGMUN_SERVICES`에서 정한다.

통문에서 권한을 거두면 다음 조회부터 보이지 않는다. 직접 모드의 화면은 탭이 보이는 동안 15초마다 다시 조회한다. MsgMan과 끊겨도 보관한 요청은 조회할 수 있다.

| `decisionStatus` | 뜻 |
|---|---|
| `legacy` | 이전 단계 모드. `decisions`는 비어 있고 브라우저가 통문에서 직접 받는다 |
| `connected` | MsgMan에 등록되어 받고 있다 |
| `disconnected` | MsgMan과 끊겼다. 보관한 요청만 보인다 |
| `unavailable` | 저장소를 읽지 못했다. `decisions`는 비어 있지만 요청이 없다는 뜻이 아니다 |

## 헤더 검사

두 헤더는 하나씩만 있어야 한다. 헤더가 없거나 둘 이상이거나 아래에 하나라도 어긋나면 위의 모든 경로가 401로 답한다. 틀린 항목만 걸러 내지 않고 요청을 거절한다. 거절에도 `Cache-Control: no-store`를 붙인다. 서비스 목록이 비어 있는 것은 오류가 아니다.

- 서비스마다 `name`, `title`, `group`이 있다. `MAN`에는 문자열 배열 `subscribe`를 더할 수 있다. 다른 필드는 없다.
- `name`은 `^[a-z][a-z0-9-]{0,62}$`이고 `-`로 끝나지 않으며 겹치지 않는다. `front`, `api`, `ws`, `v1`, `health`, `tongmun`은 예약되어 쓸 수 없다.
- `title`은 비어 있지 않고 제어 문자가 없다.
- `group`은 `MAN`, `APP`, `ADM` 가운데 하나다.

## 시험과 빌드

Go 1.27.5와 위에 적은 용골 개발판이 필요하다. 저장소 루트에서 실행한다. `yongl gen`은 기존 `artifacts`를 지우고 다시 만든다. 생성물은 고치지 않고 명세를 고쳐 다시 생성한다.

```sh
yongl check yongol
yongl gen yongol artifacts
cd artifacts/backend
go test ./...
go build -o frontman ./cmd/frontman
```

서버는 `./frontman serve`로 띄운다. `yongol/cli/custom/go.mod`가 통문 Go SDK를 상대 경로 `replace`로 가리키므로 [통문](https://github.com/tongmun/tongmun) 저장소를 이 저장소와 나란히(`../tongmun`) 두어야 빌드된다.

업무 코드의 단위시험만 돌릴 때도 저장소 루트에서 실행한다.

```sh
(cd yongol/cli/custom && go test ./pkg/home/)
```

### 직접 모드 검증

격리된 루프백에서 용골로 생성한 FrontMan·MsgMan·통문을 임시 PostgreSQL과 함께 실행했다. 사용자와 인증서는 시험용으로 만들었다.

- 실제 상호 TLS로 구독하고, DB 쓰기를 실패시켰을 때 ACK를 보내지 않는지 확인했다. 오류를 해소하자 재접속해 한 번만 저장했다.
- FrontMan 중단 중 발행한 요청을 재시작 후 받았다. MsgMan을 중단해도 이미 보관한 요청은 조회됐다.
- Chromium에서 사용자 두 명의 목록이 분리되고 브라우저는 WebSocket을 열지 않는 것을 확인했다. 로그아웃 후 두 세션 모두 API 접근이 거절됐다.

### 이전 단계 검증

직접 모드를 넣기 전의 판으로 아래 동작을 확인했다.

- 네 경로는 200, 등록되지 않은 경로는 404로 답한다. 빈 서비스 목록도 정상으로 처리한다.
- 헤더가 없거나 겹치거나 형식이 틀리면 401과 `Cache-Control: no-store`로 답한다.
- Chromium의 너비 320, 390, 1440에서 화면이 동작하고, 모의 통문 WebSocket으로 보낸 권한 철회를 처리한다.
- 모의 통문이 알림 연결을 503으로 거절하면 미연결로 표시하고 사용자가 다시 연결을 누를 때만 재시도한다.
- 통문과의 HTTPS 합동시험에서 합성 토큰으로 2단계 인증 미완료(401)와 완료(204)를 구분했다. Chromium의 외부 출처 로그아웃은 403으로 거절됐고 기존 세션은 유효했다. 같은 출처 로그아웃은 303으로 로그인 화면에 돌아갔고 이후 홈 API는 401로 답했다.
