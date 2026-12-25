# 홈 정보

통문이 이 요청에 넣은 사용자와 서비스, 그 사용자에게 온 결정 요청을 답한다. 결정 요청은 `decision.requested` 의 구독이 허락된 토문의 것만 읽는다.

## tangdown:주제

- 이 문서는 `home` 의 `Home` 이다

## tangdown:참조

- `홈` 은 `consumer/pkg/home` 에서 참조한다
- `response` 은 `tangstd/response` 에서 참조한다

## tangdown:업무

- `Home` 을 한다면
  1. {email: 맥락["request"]["x-tongmun-email"], services: 맥락["request"]["x-tongmun-services"]} 로 `홈`.`Admit` 해서 {email: 맥락["home"]["email"], services: 맥락["home"]["services"]} 에 쓴다
  2. {email: 맥락["home"]["email"], services: 맥락["request"]["x-tongmun-services"]} 로 `홈`.`Decisions` 해서 {decisions: 맥락["home"]["decisions"], decision-status: 맥락["home"]["decision-status"]} 에 쓴다
  3. {email: 맥락["home"]["email"], services: 맥락["home"]["services"], decisions: 맥락["home"]["decisions"], decision-status: 맥락["home"]["decision-status"]} 로 `response`.`JSON` 한다
