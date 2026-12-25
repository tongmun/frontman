# FrontMan

FrontMan은 [통문](https://github.com/tongmun/tongmun)이 확인한 사용자에게 그 사람이 쓸 수 있는 서비스를 보여 주는 첫 화면이다. 용골 명세(`yongol/`)에서 서버를 생성한다.

빌드하려면 `/`로 끝나는 경로(`/front/`)와 `auth.type: tongmun`을 지원하는 용골 개발판이 필요하다. 개발판도 버전을 `1.1.0`으로 표시하므로 버전 문자열로는 지원 여부를 구별할 수 없다.

로컬에서 용골로 생성한 통문과 FrontMan을 함께 검증했다. 운영 환경과 Google 실계정은 사용하지 않았다.

## 신뢰 경계

FrontMan은 통문만 부르는 내부 서버다. 로그인, 세션, 서비스별 접근 권한은 통문이 맡는다. 이 인증 위임은 용골 매니페스트에 `backend.auth.type: tongmun`으로 선언한다. FrontMan은 통문이 요청마다 넣는 두 헤더를 그대로 믿으며, **보낸 쪽이 통문인지는 스스로 확인하지 못한다. 통문 말고는 닿을 수 없는 곳에 두어야 한다.**

| 헤더 | 값 |
|---|---|
| `X-Tongmun-Email` | 사용자의 전자우편(ASCII) |
| `X-Tongmun-Services` | 그 사용자가 쓸 수 있는 서비스의 JSON 배열을 채움 문자 없는 base64url로 적은 것 |

통문은 브라우저가 보낸 같은 이름의 헤더를 버린다. FrontMan은 받은 값을 저장하지 않고 다른 곳에 묻지 않는다.

로그인 세션은 같은 출처로 보내는 form POST로 끝낸다. 용골 기본값인 `Referrer-Policy: no-referrer`에서는 이 요청의 `Origin`이 `null`이 되어 거절되므로, 매니페스트에 `backend.security_headers.referrer_policy: same-origin`을 선언한다.

## 경로

| 경로 | 응답 |
|---|---|
| `GET /`, `GET /front`, `GET /front/` | 첫 화면. 누구에게나 같은 HTML이고 사용자의 정보는 없다 |
| `GET /api/front/home` | 이 요청의 `email`과 `services` |

계약은 [openapi.yaml](yongol/cli/api/openapi.yaml)에 있다. 두 헤더는 네 작업 모두의 필수 매개변수다.

HTML은 통문의 로그인 화면처럼 용골 `custom/pkg`에 `go:embed`로 넣고 `response.File`로 응답한다. STML은 쓰지 않는다.

## 결정 요청

통문 인증을 마친 브라우저가 통문의 `/ws/tongmun`에 접속해 결정 요청만 받는다. 연결이 끊긴 동안의 결정 요청은 복구하지 못한다. FrontMan에는 자체 WebSocket도 서버 쪽 구독도 없다.

최종 도식의 목표는 외부 HTTPS는 통문을 거치고, 내부 쿠버토문의 결정 요청은 MsgMan과 직접 mTLS WSS로 주고받는 것이다. 현재는 위의 `/ws/tongmun` 수신만 있으며, MsgMan 분리 모드의 전달과 복구는 지원하지 않는다.

## 헤더 검사

두 헤더는 하나씩만 있어야 한다. 헤더가 없거나 둘 이상이거나 아래에 하나라도 어긋나면 위의 모든 경로가 401로 답한다. 틀린 항목만 걸러 내지 않고 요청을 거절한다. 거절에도 `Cache-Control: no-store`를 붙인다. 서비스 목록이 비어 있는 것은 오류가 아니다.

- 서비스마다 `name`, `title`, `group` 세 필드만 있다.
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
go build -o frontman ./cmd
```

업무 코드의 단위시험만 돌릴 때도 저장소 루트에서 실행한다.

```sh
(cd yongol/cli/custom && go test ./pkg/home/)
```

이 순서로 만든 서버를 루프백에서 띄워 확인한 것은 다음과 같다.

- 네 경로는 200, 등록되지 않은 경로는 404로 답한다. 빈 서비스 목록도 정상으로 처리한다.
- 헤더가 없거나 겹치거나 형식이 틀리면 401과 `Cache-Control: no-store`로 답한다.
- Chromium의 너비 320, 390, 1440에서 화면이 동작하고, 모의 통문 WebSocket으로 보낸 권한 철회를 처리한다.
- 모의 통문이 알림 연결을 503으로 거절하면 미연결로 표시하고 사용자가 다시 연결을 누를 때만 재시도한다.
- 통문과의 HTTPS 합동시험에서 합성 토큰으로 2단계 인증 미완료(401)와 완료(204)를 구분했다. Chromium의 외부 출처 로그아웃은 403으로 거절됐고 기존 세션은 유효했다. 같은 출처 로그아웃은 303으로 로그인 화면에 돌아갔고 이후 홈 API는 401로 답했다.
