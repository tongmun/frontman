# FrontMan

![버전 v0.0.1](https://img.shields.io/badge/version-v0.0.1-444444) [![통문 설치판 v0.0.1](https://img.shields.io/badge/tongctl-v0.0.1-222222)](https://github.com/tongmun/tongctl/releases/tag/v0.0.1)

FrontMan은 [통문](https://github.com/tongmun/tongmun)이 확인한 사용자에게 그 사람이 쓸 수 있는 서비스를 보여 주는 첫 화면이다. 용골 명세(`yongol/`)에서 서버를 생성한다.

MAN은 토문의 업무 화면, APP은 사용자가 만든 업무 앱, ADM은 출시한 사이트의 관리자 화면을 모은다. 허용된 아이콘을 선택하면 `/{서비스명}/`을 연다. 토문 설치와 관리는 MAN의 **＋ 토문 추가**에서 시작한다.

## 로컬에서 MAN 탭 읽기

로컬 관리자로 접속하면 서비스 목록과 함께 두 안내 카드가 나타난다. **FrontMan**을 누르면 결정 요청을 받는 MsgMan 연결 상태와 마지막 확인 시각을 볼 수 있다. **PhoneMan**은 Android 앱의 역할과 로컬 모드의 연결 제한을 안내한다. 실기기 연결에는 별도의 HTTPS 환경과 기기 승인이 필요하다.

탭의 숫자는 안내 카드를 포함한 표시 항목 수다. 실행 중인 파드 수는 이 숫자로 알 수 없다. 통문에 같은 이름의 서비스가 등록되면 해당 서비스 링크가 안내 카드를 대신한다. 고급 모드에서는 안내 카드를 표시하지 않는다.

격리된 로컬 설치에서 선택 서비스까지 등록하고 시험용 조회 권한을 설정한 뒤, Windows Chrome의 320·390·1280px 화면에서 웹 서비스 9개와 안내 카드 2개를 열어 확인했다. 새 설치에 표시되는 항목은 실제 등록과 권한에 따라 달라진다. 실계정 설치·퇴역은 검증하지 않았다.

## 신뢰 경계

FrontMan은 통문만 부르는 내부 서버다. 로그인, 세션, 서비스별 접근 권한은 통문이 맡는다. 이 인증 위임은 용골 매니페스트에 `backend.auth.type: tongmun`으로 선언한다. FrontMan은 통문이 요청마다 넣는 두 헤더를 그대로 믿으며, **보낸 쪽이 통문인지는 스스로 확인하지 못한다. 통문 말고는 닿을 수 없는 곳에 두어야 한다.**

| 헤더 | 값 |
|---|---|
| `X-Tongmun-Email` | 사용자의 전자우편(ASCII) |
| `X-Tongmun-Services` | 그 사용자가 쓸 수 있는 서비스의 JSON 배열을 채움 문자 없는 base64url로 적은 것 |

로컬 게이트에서는 통문이 `X-Tongmun-Local-Origin`을 별도로 넣는다. 이 값과 요청 호스트가 일치하고 브라우저가 `http://localhost:<포트>`에서 열렸을 때만 ‘로컬 관리자’로 표시하고 로그인·로그아웃을 숨긴다. 이 표시는 권한을 부여하지 않는다. 통문은 외부 요청에 담긴 같은 이름의 헤더를 제거해야 한다.

통문은 브라우저가 보낸 같은 이름의 헤더를 버린다. FrontMan은 받은 두 헤더를 저장하지 않고 다른 곳에 묻지 않는다.

로그아웃은 같은 출처의 `POST /api/tongmun/logout`으로 요청한다. 폼을 보낼 때 통문이 `Origin`을 확인할 수 있도록 [매니페스트](yongol/manifest.yaml)에 `backend.security_headers.referrer_policy: same-origin`을 명시한다.

## 경로

| 경로 | 응답 |
|---|---|
| `GET /`, `GET /front`, `GET /front/` | 첫 화면. 누구에게나 같은 HTML이고 사용자의 정보는 없다 |
| `GET /api/front/home` | 이 요청의 `email`과 `services`, 이 사용자에게 온 결정 요청 `decisions`와 그 수신 상태 `decisionStatus` |

계약은 [openapi.yaml](yongol/cli/api/openapi.yaml)에 있다. 서버를 띄우는 명령 `frontman serve`의 계약은 [opencli.yaml](yongol/cli/api/opencli.yaml)에 있다. 두 헤더는 네 작업 모두의 필수 매개변수다.

HTML은 용골 `custom/pkg`에 `go:embed`로 넣고 `response.File`로 응답한다. 통문 Go SDK의 `pkg/ui`에서 제공하는 `ui.Render`가 공통 스타일과 통문 표식, 공식 소나무 로고와 파비콘을 삽입한다. 첫 화면은 합성한 HTML의 스타일과 스크립트를 기준으로 CSP 해시를 계산한다. 외부 이미지나 글꼴을 요청하지 않는다.

## MAN에서 PushMan 열기

[통문 서비스 목록](https://github.com/tongmun/tongmun#pushman-등록-예시)에 웹 기능이 있는 PushMan을 `name=pushman`, `title=PushMan`, `group=MAN`으로 등록하면 허용된 사용자에게 `/pushman/` 카드가 표시된다. TRMan이 관리하는 대상은 준비 완료 뒤 열 수 있다. FrontMan에 별도 GitHub 계정이나 토큰을 등록할 필요가 없다.

저장소 조회와 정책 변경은 통문을 거쳐 PushMan이 처리한다. 카드가 보인다고 해서 정책 변경이나 GitHub 반출이 허용되지는 않는다.

## MAN에서 토문 관리

통문이 사용자의 MAN 목록에 `trman`을 포함하고 TRMan이 `GET /api/trman/catalog`를 허용해야 **＋ 토문 추가**가 나타난다. 읽기 전용 현황판 `/trman/` 아이콘은 그 뒤 브라우저가 같은 출처의 `GET /trman/`에서 200과 `text/html`을 확인한 경우에만 나타난다. 이 확인이 실패해도 토문 관리에는 영향이 없다. 두 관리 API는 [FrontMan 화면](yongol/cli/custom/pkg/home/page.html)이 같은 출처의 통문을 거쳐 [TRMan](https://github.com/tongmun/trman)에 요청한다. FrontMan 서버는 배포 권한이나 클러스터 자격 증명을 사용하지 않는다. 검토 화면에서 등록 세대, 웹·API 경로, 내부 포트, OpenAPI와 정책 지문을 확인할 수 있다.

통문은 서비스 접근 권한과 변경 요청의 출처를 검사한다. TRMan은 통문이 넣은 전자우편을 `TRMAN_ADMINS`와 대조하고 변경 시 HTTPS 출처를 다시 확인한다. GateMan에서 계약을 강제하는 경우 아래 두 경로와 메서드를 실제 정책에 반영해야 한다. 홈 경로만 허용하면 관리 화면은 사용할 수 없다.

이름이나 설명으로 검색하고 카드에서 버전, 자원, 의존 토문, 권한과 발행·구독 주제를 확인한다. 상세 검토에서 작업과 버전을 고르면 이미지 경로와 SHA-256 지문, 변경할 권한과 주제가 보인다. 의존 토문이 준비되지 않았으면 설치를 보류한다. 다른 토문이 사용 중이면 정지와 퇴역을 보류한다.

| 현재 상태 | 검토할 수 있는 작업 |
|---|---|
| 미설치 | 선택한 버전 설치 |
| 활성 | 재발행 또는 다른 버전으로 업데이트, 정지, 퇴역 |
| 정지 | 같은 버전 재개, 퇴역 |
| 준비 중 또는 실패 | 진행 단계와 사유 확인 후 정지 또는 퇴역. 웹 등록 대기 중에는 재발행 업데이트 가능 |
| 미등록, 확인 불가, 퇴역 | 조회만 가능 |

버전 `0.0.1`을 유지한 채 새 이미지가 발행되면 TRMan이 `items[].reissue`로 별도 승인값을 제공한다. **재발행 업데이트**에서 현재 지문과 새 지문, 권한 변경을 비교한다. 승인한 경우에만 기존 `revision`과 재발행판의 `version`, `approval`을 사용해 `update`를 요청한다. 카탈로그를 새로 읽어도 자동으로 업데이트하지 않는다.

작업마다 확인란을 선택하고 요청 버튼을 눌러야 한다. 작업이나 버전을 바꾸면 다시 승인해야 한다. 브라우저는 `POST /api/trman/change`에 `name`, `version`, `action`, `revision`, `approval`, `confirmed: true`를 JSON으로 보낸다. TRMan은 승인 대상과 현재 상태를 다시 대조한다. 퇴역은 권한을 회수하고 실행을 끝내며 업무 자료·백업·이력은 보존한다.

변경 응답을 받은 뒤 카탈로그를 다시 읽는다. 준비 중인 토문이 있으면 15초 간격으로 상태를 확인한다. 상세 검토 중에는 자동 조회를 멈춘다. 관리 대상은 카탈로그에서 `state=active`와 `ready=true`를 확인하고 통문이 해당 MAN 화면을 허용해야 열 수 있다. 화면이 없는 토문은 관리 창에서 단계와 사유를 확인한다.

인증이 만료되면(401) 홈을 비우고 관리자 권한이 없으면(403) 관리 창과 ＋를 숨긴다. 승인 내용이 바뀌거나 충돌하면(409) 상태를 다시 조회하고 새로 승인해야 한다. 응답을 확인하지 못한 경우에도 변경을 자동으로 다시 보내지 않는다. **상태 확인**으로 처리 결과부터 확인한다.

## 동적 웹 등록

[등록 관측](yongol/cli/custom/pkg/home/web.go)은 `frontman-trman-db` Secret의 `pgpass`와 `ca.crt`를 `/run/trman`에 읽기 전용으로 마운트한 경우에만 사용한다. 결정 요청 수신과 독립적이다. 기존 DNS와 `postgres.postgres.svc:5432`에만 추가 송신이 필요하다. 연결은 `verify-full`이며 `tongmun` DB의 `trman_web_frontman` 역할은 `trman.web_desired` 조회와 `trman.web_receipts`의 자기 관측행만 사용한다. FrontMan은 계정이나 권한을 만들지 않는다.

10초 간격으로 최신 등록의 경로·서비스·지문과 GateMan·RoleMan·통문의 확인을 대조한 뒤 목록 반영 여부를 회신한다. 관측에 실패하거나 등록이 만료되면 동적 항목을 제외한다. 통문은 동적 MAN에만 `webToken`을 넣어야 한다. 이름과 토큰이 모두 일치하는 항목만 해당 사용자의 목록과 결정 요청 범위에 남는다. 토큰은 웹에 노출하지 않는다. 별도 등록 절차 없이 통문이 직접 위임하는 초기 서비스에는 이 필드를 넣지 않는다.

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

직접 모드에서 FrontMan은 접속할 때마다 `decision.requested` 구독과 [Tangdown 수신 조건](yongol/cli/custom/pkg/home/subscriptions/decision.md)을 함께 등록한다. 용골이 구독 문서를 생성물에 복사하고 `go:embed`가 원문을 실행 파일에 포함한다. MsgMan은 발행 대상과 권한을 먼저 확인하고 `payload.type`이 `decision_required`인 새 메시지만 FrontMan에 배달한다. 조건은 주제 승인 범위를 넓히지 않는다. 기존 배달도 받을 수 있으므로 FrontMan이 아래 계약을 다시 검사한다.

모든 MsgMan 인스턴스가 `register.subscription_rules`를 지원하고 통문 Go SDK에 `Config.SubscriptionRules`가 있는지 확인한 뒤 이 판을 사용한다. 등록이 거절돼도 조건을 빼고 재시도하지 않는다.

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

이 계약은 직접 모드용이다. 분리된 통문의 호환 경로 `/ws/tongmun`은 503으로 응답한다. 이전 단계 모드에서는 이 계약으로 보낸 요청이 보이지 않는다.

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

## 비공개 초기 설치

[Kustomize 구성](k8s/kustomization.yaml)은 `tongctl init`의 오프라인 묶음에 넣을 FrontMan 원본이다. [서버와 인증서](k8s/frontman.yaml), [통신 정책](k8s/networkpolicy.yaml)을 렌더링한 배포 파일은 묶음의 `frontman/k8s/init.json`에 Kubernetes `v1/List`로 둔다. 저장소에 키나 인증서 원문을 두지 않는다.

- 네임스페이스·ServiceAccount·Deployment·Service 이름은 모두 `frontman`이다. 통문이 접근할 주소는 `http://frontman.frontman.svc:8080`이다. ClusterIP만 사용한다. 통문에는 서비스 이름 `front`로 등록한다.
- 비공개판은 Linux amd64용 정적 실행 파일 한 개로 만든 OCI 이미지다. `registry.invalid`는 오프라인 식별용이다. `imagePullPolicy: Never`이므로 실행 가능한 각 노드의 런타임에 지정한 참조와 다이제스트가 사전에 준비돼야 한다. 렌더링만으로 이미지를 가져오거나 설치하지 않는다.
- 복제본 하나를 교체 방식으로 실행한다. 컨테이너는 UID·GID 65532로 실행하며 서비스 계정 토큰이나 발급자 개인 키를 마운트하지 않는다.
- NetworkPolicy를 집행하는 CNI가 필요하다. 입구는 `tongmun` 네임스페이스의 `app.kubernetes.io/name=tongmun` 파드에만 연다. 출구는 MsgMan, PostgreSQL, DNS로 한정한다. 대상 파드의 레이블과 반대편 정책, 같은 파드에 적용되는 다른 허용 정책도 확인한다.

아래 입력은 모두 `frontman` 네임스페이스에 별도로 준비한다.

| 자원 | 조건 |
|---|---|
| Secret `frontman-issuer-ca` | 네임스페이스 전용 Issuer가 사용할 발급용 CA의 `tls.crt`와 `tls.key`. MsgMan이 이 발급 체인을 신뢰해야 한다 |
| ConfigMap `frontman-msgman-ca` | `msgman.msgman.svc` 서버를 검증할 `ca.crt` |
| ConfigMap `frontman-postgres-ca` | `postgres.postgres.svc` 서버를 검증할 `ca.crt`. PostgreSQL이 TLS와 해당 호스트명을 지원해야 한다 |
| Secret `frontman-db` | `postgres.postgres.svc:5432`의 `frontman` 데이터베이스와 `frontman` 계정에 맞는 `pgpass`. 전용 스키마와 표를 만들 권한이 필요하다 |

cert-manager의 Certificate가 `frontman-tls`를 발급한다. 기존 Secret이 있다면 소유권과 발급 이력을 먼저 확인하고 임의로 덮어쓰지 않는다. MsgMan에 인스턴스 `front`와 단일 URI SAN `spiffe://tongmun.com/ns/frontman/sa/frontman`을 연결해 `decision.requested` 구독만 승인한다. 구독 등록은 서버가 접속할 때 한다.

**준비 판정** — 파드의 TCP 검사는 8080 포트가 열렸는지만 본다. 실제 연동은 인증한 관리자가 통문을 거쳐 `GET /api/front/home`에서 200과 `decisionStatus=connected`를 확인한다. MAN 관리가 필요하면 같은 응답의 `trman` 허용과 카탈로그 접근도 확인한다. 비인증 요청의 401이나 홈의 200만으로는 MsgMan 연결을 판정할 수 없다.

초기 설치의 AuditMan 실관측은 관리자 인증(`admin_authenticated`), 홈 응답(`front_home_200`), 결정 요청 연결(`decision_connected`), 카탈로그 응답(`trman_catalog_200`), GateMan 정책 집행(`gateman_enforcing`)을 모두 요구한다. 아래 합성 시험 결과는 실관측 증거로 사용할 수 없다.

## 시험과 빌드

Go 1.27.5와 `/front/`, `backend.auth.type: tongmun`, `custom/pkg/home/subscriptions/`의 구독 문서 복사를 지원하는 용골로 빌드한다. 이전 v11 개발본은 구독 문서를 YGP-002로 거절하므로 구독 문서 지원판이 필요하다. 저장소 루트에서 실행한다. `yongl gen`은 기존 출력 폴더를 다시 만들므로 아래 예시는 `artifacts`가 없는 작업 사본에서 실행한다. 생성물은 고치지 않고 명세를 고쳐 다시 생성한다.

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

### MAN 관리 화면 검증

용골 v11 개발본으로 검사·생성한 서버의 `pkg/home` 시험과 Chromium 화면 검증을 통과했다. 화면 너비는 320·390·1440px였다. 루프백에서 실제 FrontMan의 HTML과 홈 응답을 사용하고 통문 위임 헤더와 TRMan 응답은 합성했다.

- MAN의 ＋ 표시 조건, APP·ADM 이동, 설명 검색, 버전 변경 시 승인 초기화, 의존 관계에 따른 작업 보류를 확인했다.
- 다섯 작업의 요청 본문과 같은 출처의 Origin, 연속 클릭 시 단일 전송, 충돌 후 재승인, 준비 상태와 화면 접근 권한을 각각 확인했다.
- 미등록·확인 불가 상태, 401·403·409·503 응답과 재조회를 확인했다. 합성 시험은 TRMan의 실제 배포·권한 회수·자료 보존 결과를 검증하지 않는다.

### 직접 모드 검증

구독 문서 지원판에서 원문과 생성물을 바이트 단위로 대조했다. 격리 환경에서 최초 등록과 재접속 후 MsgMan 원장에 같은 원문이 등록됐고, 진행 보고는 배달 원장에 들어가지 않았다. FrontMan 중단 중에 발행한 지정 결정 요청은 복구 후 저장과 인수 확인까지 마쳤다.

비공개판은 오프라인 Kustomize 렌더링과 OCI 매니페스트·설정·레이어·실행 파일의 지문 대조를 마쳤다. 이미지에서 꺼낸 실행 파일로 격리된 통문·MsgMan·임시 PostgreSQL과 연동해 클라이언트 인증서, PostgreSQL `verify-full`, 인증 후 홈의 `connected`와 `trman` 목록을 확인했다. 인증서와 관리자는 합성 자료를 사용했다. 실제 파드 기동, cert-manager 발급, Secret 마운트, NetworkPolicy 집행과 전체 설치 묶음은 이 시험의 범위 밖이다.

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
