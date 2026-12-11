package core

import (
	"testing"

	"scritto/mailmessage"
)

func unsubscribeWayOf(t *testing.T, headers string) *unsubscribeWay {
	t.Helper()
	parsed, _ := mailmessage.Parse([]byte("From: letters@news.example\r\n" + headers + "Subject: Hi\r\n\r\nHello\r\n"))
	return findUnsubscribeWay(parsed)
}

func TestOneClickComesFirstThenAnEmailThenTheWebPage(t *testing.T) {
	both := "List-Unsubscribe: <mailto:leave@news.example?subject=stop>, <https://news.example/u?id=7>\r\n"
	expectEqual(t, *unsubscribeWayOf(t, both+"List-Unsubscribe-Post: List-Unsubscribe=One-Click\r\n"),
		unsubscribeWay{kind: unsubscribeWithOneClick, address: "https://news.example/u?id=7"})
	expectEqual(t, *unsubscribeWayOf(t, both),
		unsubscribeWay{kind: unsubscribeByEmail, to: "leave@news.example", subject: "stop", body: "Unsubscribe"})
	expectEqual(t, *unsubscribeWayOf(t, "List-Unsubscribe: <https://news.example/u>\r\n"),
		unsubscribeWay{kind: unsubscribeOnAWebPage, address: "https://news.example/u"})
	expectEqual(t, unsubscribeWayOf(t, "") == nil, true)
}
