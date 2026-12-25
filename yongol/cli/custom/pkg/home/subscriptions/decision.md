## tangdown:주제
- 이 문서는 `policy` 의 `Subscription` 이다
## tangdown:참조
- `비교` 는 `tangstd/expression` 에서 참조한다
## tangdown:규칙
- `결정 요청` 은 {value: 맥락["payload"]["type"], target: "decision_required"} 을 기준으로 하는 `비교`.`Equals` 쓰는 규칙이다
## tangdown:사안
- `수신` 의 경우에
  1. `결정 요청` 은 일반 규칙이다
