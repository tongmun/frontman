# 홈 정보

통문이 이 요청에 넣은 사용자와 서비스만 답한다. 저장하지 않고 다른 곳에 묻지 않는다.

## tangdown:주제

- 이 문서는 `home` 의 `Home` 이다

## tangdown:참조

- `홈` 은 `consumer/pkg/home` 에서 참조한다
- `response` 은 `tangstd/response` 에서 참조한다

## tangdown:업무

- `Home` 을 한다면
  1. {email: 맥락["request"]["x-tongmun-email"], services: 맥락["request"]["x-tongmun-services"]} 로 `홈`.`Admit` 해서 {email: 맥락["home"]["email"], services: 맥락["home"]["services"]} 에 쓴다
  2. {email: 맥락["home"]["email"], services: 맥락["home"]["services"]} 로 `response`.`JSON` 한다
