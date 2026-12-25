# 첫 화면의 서버 띄우기

`홈`은 직접 모드일 때 MsgMan 구독을 열어 결정 요청을 뒤에서 인수한다. 용골이 생성한 서버가 통문이 넘긴 요청을 받는다. 서버가 끝나면 구독을 닫는다.

## tangdown:주제

- 이 문서는 `app` 의 `Serve` 이다

## tangdown:참조

- `홈` 은 `consumer/pkg/home` 에서 참조한다
- `서버` 는 `yongol/serve` 에서 참조한다

## tangdown:업무

- `Serve` 를 한다면
  1. `홈`.`Open` 한다
  2. `서버`.`Run` 한다
  3. `홈`.`Close` 한다
