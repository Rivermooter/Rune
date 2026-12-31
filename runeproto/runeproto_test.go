package runeproto

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

const sample = `{
  "id": "01JH8Z3K9QX4M2T7V6B5N1C0DE",
  "seq": 1842,
  "type": "message.created",
  "time": 1767112800000,
  "platform": "qq",
  "account": "bot-meeting",
  "chat_type": "group",
  "chat_id": "g_7F3A",
  "sender_id": "u_29C1",
  "sender_name": "小明",
  "message_id": "qq_msg_5521",
  "mentions": ["bot-meeting"],
  "mentioned_me": true,
  "text": "@会议助手 看下这张图 [图片] [语音: 明天下午三点开会]",
  "parts": [
    {"type": "mention", "user_id": "bot-meeting", "text": "@会议助手"},
    {"type": "text", "text": "看下这张图"},
    {"type": "image", "file": {"id": "f_01JH8Z3MA1", "mime": "image/jpeg", "size": 482113, "width": 1280, "height": 960}},
    {"type": "voice", "file": {"id": "f_01JH8Z3MB7", "mime": "audio/wav", "size": 96044, "duration_ms": 3000, "transcript": "明天下午三点开会"}}
  ]
}`

func TestSampleMessage(t *testing.T) {
	var m Message
	if err := json.Unmarshal([]byte(sample), &m); err != nil {
		t.Fatal(err)
	}
	if m.Type != TypeMessageCreated || m.ChatType != ChatGroup || !m.MentionedMe {
		t.Fatalf("字段没读对: %+v", m)
	}
	if len(m.Parts) != 4 || m.Parts[3].Type != PartVoice || m.Parts[3].File.Transcript != "明天下午三点开会" {
		t.Fatalf("消息段没读对: %+v", m.Parts)
	}
}

func TestForBotDropsRaw(t *testing.T) {
	m := Message{ID: "x", Raw: json.RawMessage(`{"a":1}`)}
	b := m.ForBot(7)
	if b.Seq != 7 || b.Raw != nil {
		t.Fatalf("ForBot 结果不对: %+v", b)
	}
	if m.Raw == nil {
		t.Fatal("ForBot 不应改动原消息")
	}
}

func TestActionFrame(t *testing.T) {
	f, err := ActionFrame("turn-88-reply-1", ActionSendMessage, SendMessageParams{
		Platform: "qq", Account: "bot-meeting", ChatType: ChatGroup, ChatID: "g_7F3A",
		Parts: []Part{{Type: PartText, Text: "已记下"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var p SendMessageParams
	if err := json.Unmarshal(f.Params, &p); err != nil || p.ChatID != "g_7F3A" {
		t.Fatalf("参数没包对: %v %+v", err, p)
	}
}

func TestRetryable(t *testing.T) {
	cases := map[int]bool{0: false, 10001: false, 20003: true, 30001: true, 30002: false}
	for code, want := range cases {
		if got := Retryable(code); got != want {
			t.Errorf("Retryable(%d) = %v, want %v", code, got, want)
		}
	}
}

func TestThreadAddress(t *testing.T) {
	m := Message{ID: "x", Platform: "discord", Account: "dc-main", ChatType: ChatThread,
		ChatID: "1199887766", ChatParent: "613425648685547541", ReplyToMessageID: "1199887700", Parts: []Part{}}
	b, _ := json.Marshal(m)
	var back map[string]any
	_ = json.Unmarshal(b, &back)
	if back["chat_parent"] != "613425648685547541" || back["chat_type"] != "thread" || back["reply_to_message_id"] != "1199887700" {
		t.Fatalf("JSON 字段不对: %s", b)
	}
	b, _ = json.Marshal(Message{ID: "y", Parts: []Part{}})
	if strings.Contains(string(b), "chat_parent") || strings.Contains(string(b), "reply_to_message_id") {
		t.Fatalf("空的可选字段不该出现: %s", b)
	}
}

func TestResultFrame(t *testing.T) {
	ok := ResultFrame("e1", SendMessageResult{MessageID: "m1"}, nil)
	if !ok.OK || ok.Err() != nil || !strings.Contains(string(ok.Data), `"message_id":"m1"`) {
		t.Fatalf("成功帧不对: %+v", ok)
	}
	bad := ResultFrame("e2", nil, Errorf(CodeOffline, "没连着"))
	err := bad.Err()
	if bad.OK || bad.Code != CodeOffline || err == nil || AsError(err).Code != CodeOffline {
		t.Fatalf("失败帧不对: %+v", bad)
	}
	if AsError(errors.New("x")).Code != CodeInternal {
		t.Fatal("没有码的错误应算 20002")
	}
}
