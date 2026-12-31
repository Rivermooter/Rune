package adapter_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/Rivermooter/Rune/adapter"
	runeproto "github.com/Rivermooter/Rune/runeproto"
)

// fakeFord 是一个最小的 Ford：认 token、收事件回 result、按测试要求发 action。
type fakeFord struct {
	token  string
	events chan runeproto.Message
	conns  chan *websocket.Conn
	drop   atomic.Bool // 第一次收到事件时先断开，不回 result
}

func (f *fakeFord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v1/files":
		if r.Header.Get("Authorization") != "Bearer "+f.token {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"ok":false,"code":10003,"message":"token 不对"}`))
			return
		}
		r.ParseMultipartForm(1 << 20)
		fh := r.MultipartForm.File["file"][0]
		w.Write([]byte(`{"ok":true,"code":0,"data":{"id":"f_1","name":"` + fh.Filename + `","mime":"` + fh.Header.Get("Content-Type") + `"}}`))
		return
	case "/v1/files/f_1":
		w.Write([]byte("hello"))
		return
	}
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ctx := r.Context()
	var hello runeproto.Frame
	_, b, err := ws.Read(ctx)
	if err != nil {
		return
	}
	json.Unmarshal(b, &hello)
	if hello.Token != f.token {
		ws.Close(4001, "token 不对")
		return
	}
	if hello.Version != runeproto.Version || hello.Platform != "qq" {
		ws.Close(4003, "不对")
		return
	}
	b, _ = json.Marshal(runeproto.Frame{Op: runeproto.OpReady, Platform: "qq", Accounts: []string{"main"}, Version: runeproto.Version})
	ws.Write(ctx, websocket.MessageText, b)
	f.conns <- ws
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return
		}
		var fr runeproto.Frame
		json.Unmarshal(b, &fr)
		switch fr.Op {
		case runeproto.OpEvent:
			if f.drop.CompareAndSwap(true, false) {
				ws.CloseNow()
				return
			}
			var m runeproto.Message
			json.Unmarshal(fr.Data, &m)
			f.events <- m
			res := runeproto.ResultFrame(fr.Echo, runeproto.IngestResult{ID: "id-" + m.MessageID}, nil)
			b, _ := json.Marshal(res)
			ws.Write(ctx, websocket.MessageText, b)
		case runeproto.OpResult:
			// 交给测试读：重新塞回一个通道太绕，这里直接存进 events 的 raw
			m := runeproto.Message{MessageID: "result:" + fr.Echo, Raw: b}
			f.events <- m
		}
	}
}

func TestClient(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ford := &fakeFord{token: "adapter-token-1", events: make(chan runeproto.Message, 8), conns: make(chan *websocket.Conn, 4)}
	ford.drop.Store(true)
	srv := httptest.NewServer(ford)
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/v1/adapter"

	bad := &adapter.Client{URL: wsURL, Token: "wrong", Platform: "qq"}
	if err := bad.Run(ctx); !errors.Is(err, adapter.ErrAuth) {
		t.Fatalf("token 不对应该是 ErrAuth: %v", err)
	}

	sent := make(chan runeproto.SendMessageParams, 1)
	c := &adapter.Client{URL: wsURL, Token: "adapter-token-1", Platform: "qq",
		Sender: adapter.SenderFunc(func(ctx context.Context, p runeproto.SendMessageParams) (string, error) {
			sent <- p
			if p.ChatID == "bad" {
				return "", runeproto.Errorf(runeproto.CodeRejected, "被禁言")
			}
			return "555", nil
		})}
	go c.Run(ctx)
	<-ford.conns

	// 第一次推的时候 Ford 断了线，重连后自动再推，最后拿到 id
	res, err := c.Push(ctx, runeproto.Message{Account: "main", ChatType: "group", ChatID: "100", MessageID: "111"})
	if err != nil || res.ID != "id-111" {
		t.Fatalf("推消息: %+v %v", res, err)
	}
	if m := <-ford.events; m.Platform != "qq" || m.Type != runeproto.TypeMessageCreated {
		t.Fatalf("Ford 收到的消息没补上平台和类型: %+v", m)
	}
	if got := c.AcceptedAccounts(); len(got) != 1 || got[0] != "main" {
		t.Fatalf("认下的号: %v", got)
	}
	ws := <-ford.conns

	// Ford 让它发消息
	act, _ := runeproto.ActionFrame("ford-1", runeproto.ActionSendMessage, runeproto.SendMessageParams{
		Platform: "qq", Account: "main", ChatType: "group", ChatID: "100", Parts: []runeproto.Part{{Type: runeproto.PartText, Text: "收到"}}})
	b, _ := json.Marshal(act)
	ws.Write(ctx, websocket.MessageText, b)
	if p := <-sent; p.ChatID != "100" || p.Parts[0].Text != "收到" {
		t.Fatalf("Sender 拿到的参数不对: %+v", p)
	}
	var fr runeproto.Frame
	json.Unmarshal((<-ford.events).Raw, &fr)
	var sr runeproto.SendMessageResult
	json.Unmarshal(fr.Data, &sr)
	if fr.Echo != "ford-1" || !fr.OK || sr.MessageID != "555" {
		t.Fatalf("发送结果不对: %+v", fr)
	}

	// 平台拒绝，错误码原样带回
	act, _ = runeproto.ActionFrame("ford-2", runeproto.ActionSendMessage, runeproto.SendMessageParams{
		Platform: "qq", Account: "main", ChatType: "group", ChatID: "bad"})
	b, _ = json.Marshal(act)
	ws.Write(ctx, websocket.MessageText, b)
	<-sent
	fr = runeproto.Frame{}
	json.Unmarshal((<-ford.events).Raw, &fr)
	if fr.OK || fr.Code != runeproto.CodeRejected {
		t.Fatalf("拒绝没带回去: %+v", fr)
	}

	// 不认识的动作
	act, _ = runeproto.ActionFrame("ford-3", "dance", nil)
	b, _ = json.Marshal(act)
	ws.Write(ctx, websocket.MessageText, b)
	fr = runeproto.Frame{}
	json.Unmarshal((<-ford.events).Raw, &fr)
	if fr.OK || fr.Code != runeproto.CodeUnknownAction {
		t.Fatalf("不认识的动作: %+v", fr)
	}

	// 上传、下载
	f, err := c.Upload(ctx, "image", "a.png", "image/png", strings.NewReader("png"))
	if err != nil || f.ID != "f_1" || f.Name != "a.png" || f.Mime != "image/png" {
		t.Fatalf("上传: %+v %v", f, err)
	}
	rc, err := c.Download(ctx, "f_1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(rc)
	rc.Close()
	if string(body) != "hello" {
		t.Fatalf("下载: %q", body)
	}
}
