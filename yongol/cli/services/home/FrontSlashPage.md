# 첫 화면 `/front/`

화면은 누구에게나 같은 문서다. 사용자의 정보는 화면이 `/api/front/home`에서 따로 받는다.

## tangdown:주제

- 이 문서는 `home` 의 `FrontSlashPage` 이다

## tangdown:참조

- `홈` 은 `consumer/pkg/home` 에서 참조한다
- `response` 은 `tangstd/response` 에서 참조한다

## tangdown:업무

- `FrontSlashPage` 을 한다면
  1. {email: 맥락["request"]["x-tongmun-email"], services: 맥락["request"]["x-tongmun-services"]} 로 `홈`.`Admit` 해서 {email: 맥락["home"]["email"], services: 맥락["home"]["services"]} 에 쓴다
  2. `홈`.`Page` 해서 {content: 맥락["page"]["content"], policy: 맥락["page"]["policy"]} 에 쓴다
  3. {name: "Content-Security-Policy", value: 맥락["page"]["policy"]} 로 `response`.`Header` 한다
  4. {content: 맥락["page"]["content"], filename: "front.html", content-type: "text/html; charset=utf-8", disposition: "inline"} 로 `response`.`File` 한다
