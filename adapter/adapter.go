// Package adapter 是写 Ford 接入端用的 Go 工具包。
//
// 接入端是一个单独的小程序，可以跑在任何地方：一头接某个聊天平台（QQ、微信、Discord……），
// 一头用 WebSocket 连到 Ford 的 /v1/adapter，只做两件事：把平台上收到的消息推给 Ford，
// 按 Ford 的要求把消息发到平台上。每个平台一个接入端，各自一个仓库，按平台命名：
// Ford-QQ（程序 ford-qq）、以后的 Ford-WeChat、Ford-Discord 等，都引用这个包。
// 协议见 Rune 规范 v0.2 的“接入端怎么连 Ford”一节。
//
// 用法：
//
//	c := &adapter.Client{URL: "ws://ford:8765/v1/adapter", Token: tok, Platform: "qq",
//		Accounts: []string{"qq-main"}, Sender: mySender}
//	go c.Run(ctx)
//	res, err := c.Push(ctx, msg) // 收到一条平台消息时
package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	runeproto "github.com/Rivermooter/Rune/runeproto"
)

// ErrTooLarge 表示上传的文件超过 Ford 的上限。
var ErrTooLarge = errors.New("文件超过 Ford 的上限")

// ErrAuth 表示 Ford 不认这个接入端（token 不对，或号不归它管），重连也没用。
var ErrAuth = errors.New("Ford 拒绝了这个接入端")

var errConnLost = errors.New("和 Ford 的连接断了")

// Sender 把一条消息发到平台上，返回平台给的消息 id。
// 返回 *runeproto.Error 时错误码原样交给 bot；其它错误算 20002。
type Sender interface {
	Send(ctx context.Context, p runeproto.SendMessageParams) (messageID string, err error)
}

// SenderFunc 让普通函数当 Sender 用。
type SenderFunc func(ctx context.Context, p runeproto.SendMessageParams) (string, error)

// Send 实现 Sender。
func (f SenderFunc) Send(ctx context.Context, p runeproto.SendMessageParams) (string, error) {
	return f(ctx, p)
}

// Client 是接入端到 Ford 的连接。断了会自己重连。
type Client struct {
	URL      string   // Ford 的接入端地址，如 ws://127.0.0.1:8765/v1/adapter
	Token    string   // 配置里给这个接入端的 token
	Platform string   // 平台名，如 qq
	Accounts []string // 管哪些号；为空表示配置里给它的全部
	Sender   Sender
	Logger   *slog.Logger
	HTTP     *http.Client // 上传下载文件用，默认 5 分钟超时
	// SendTimeout 是一次发消息最多等多久，默认 60 秒。
	SendTimeout time.Duration

	mu       sync.Mutex
	cur      *session
	changed  chan struct{} // 连接变了就关掉换新的
	accepted []string
	echo     atomic.Int64
}

type session struct {
	ws      *websocket.Conn
	wmu     sync.Mutex
	pending sync.Map // echo -> chan runeproto.Frame
	done    chan struct{}
}

func (c *Client) logger() *slog.Logger {
	if c.Logger != nil {
		return c.Logger
	}
	return slog.Default()
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 5 * time.Minute}
}

// AcceptedAccounts 返回 Ford 上次认下的号；还没连上过时为空。
func (c *Client) AcceptedAccounts() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.accepted...)
}

func (c *Client) setSession(s *session) {
	c.mu.Lock()
	c.cur = s
	if c.changed != nil {
		close(c.changed)
	}
	c.changed = make(chan struct{})
	c.mu.Unlock()
}

// waitSession 等到连上 Ford。
func (c *Client) waitSession(ctx context.Context) (*session, error) {
	for {
		c.mu.Lock()
		s := c.cur
		if c.changed == nil {
			c.changed = make(chan struct{})
		}
		ch := c.changed
		c.mu.Unlock()
		if s != nil {
			return s, nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// Run 连上 Ford 并一直保持，断了就等一会儿重连（1 秒起，最多 30 秒）。
// ctx 结束时返回；Ford 拒绝 token 时返回 ErrAuth。
func (c *Client) Run(ctx context.Context) error {
	backoff := time.Second
	for {
		ready, err := c.runOnce(ctx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrAuth) {
			c.logger().Error("Ford 拒绝了这个接入端，不再重连", "err", err)
			return err
		}
		if ready {
			backoff = time.Second
		}
		wait := backoff + time.Duration(rand.Int64N(int64(backoff/2)+1))
		c.logger().Warn("和 Ford 断开了，等一会儿重连", "err", err, "wait", wait.Round(100*time.Millisecond))
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func (c *Client) runOnce(ctx context.Context) (ready bool, err error) {
	dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	ws, _, err := websocket.Dial(dctx, c.URL, &websocket.DialOptions{HTTPClient: noTimeout(c.httpClient())})
	cancel()
	if err != nil {
		return false, err
	}
	defer ws.CloseNow()
	ws.SetReadLimit(16 << 20)

	s := &session{ws: ws, done: make(chan struct{})}
	if err := s.write(ctx, runeproto.Frame{Op: runeproto.OpHello, Token: c.Token, Version: runeproto.Version,
		Platform: c.Platform, Accounts: c.Accounts}); err != nil {
		return false, err
	}
	hctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	f, err := readFrame(hctx, ws)
	cancel()
	if err != nil {
		if code := websocket.CloseStatus(err); code == 4001 || code == 4003 {
			return false, fmt.Errorf("%w: %v", ErrAuth, err)
		}
		return false, err
	}
	if f.Op != runeproto.OpReady {
		return false, fmt.Errorf("Ford 回的第一帧是 %q，不是 ready", f.Op)
	}
	c.mu.Lock()
	c.accepted = f.Accounts
	c.mu.Unlock()
	c.logger().Info("连上 Ford 了", "platform", f.Platform, "accounts", f.Accounts, "version", f.Version)

	c.setSession(s)
	defer func() {
		c.mu.Lock()
		if c.cur == s {
			c.cur = nil
		}
		c.mu.Unlock()
		close(s.done)
	}()

	sctx, scancel := context.WithCancel(ctx)
	defer scancel()
	for {
		rctx, cancel := context.WithTimeout(sctx, 90*time.Second)
		f, err := readFrame(rctx, ws)
		cancel()
		if err != nil {
			if code := websocket.CloseStatus(err); code == 4001 || code == 4003 {
				return true, fmt.Errorf("%w: %v", ErrAuth, err)
			}
			return true, err
		}
		switch f.Op {
		case runeproto.OpResult:
			if ch, ok := s.pending.LoadAndDelete(f.Echo); ok {
				ch.(chan runeproto.Frame) <- f
			}
		case runeproto.OpAction:
			go c.handleAction(sctx, s, f)
		case runeproto.OpPing:
			if err := s.write(sctx, runeproto.Frame{Op: runeproto.OpPong}); err != nil {
				return true, err
			}
		case runeproto.OpPong:
		default:
			c.logger().Debug("忽略 Ford 发来的帧", "op", f.Op)
		}
	}
}

// noTimeout 去掉 http.Client 的总超时，WebSocket 是长连接。
func noTimeout(h *http.Client) *http.Client {
	cp := *h
	cp.Timeout = 0
	return &cp
}

func readFrame(ctx context.Context, ws *websocket.Conn) (runeproto.Frame, error) {
	var f runeproto.Frame
	_, b, err := ws.Read(ctx)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("Ford 发来的不是合法 JSON: %w", err)
	}
	return f, nil
}

func (s *session) write(ctx context.Context, f runeproto.Frame) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return s.ws.Write(wctx, websocket.MessageText, b)
}

// request 发一帧，等对应的 result。连接断了返回 errConnLost。
func (s *session) request(ctx context.Context, f runeproto.Frame) (runeproto.Frame, error) {
	ch := make(chan runeproto.Frame, 1)
	s.pending.Store(f.Echo, ch)
	defer s.pending.Delete(f.Echo)
	if err := s.write(ctx, f); err != nil {
		select {
		case <-s.done:
			return f, errConnLost
		default:
		}
		return f, fmt.Errorf("%w: %v", errConnLost, err)
	}
	select {
	case res := <-ch:
		return res, nil
	case <-s.done:
		return f, errConnLost
	case <-ctx.Done():
		return f, ctx.Err()
	}
}

func (c *Client) handleAction(ctx context.Context, s *session, f runeproto.Frame) {
	reply := func(data any, err error) {
		if werr := s.write(ctx, runeproto.ResultFrame(f.Echo, data, err)); werr != nil {
			c.logger().Warn("回 Ford 失败", "echo", f.Echo, "err", werr)
		}
	}
	if f.Action != runeproto.ActionSendMessage {
		reply(nil, runeproto.Errorf(runeproto.CodeUnknownAction, "这个接入端不认识动作 %q", f.Action))
		return
	}
	var p runeproto.SendMessageParams
	if err := json.Unmarshal(f.Params, &p); err != nil {
		reply(nil, runeproto.Errorf(runeproto.CodeBadParams, "参数解不开: %v", err))
		return
	}
	if c.Sender == nil {
		reply(nil, runeproto.Errorf(runeproto.CodeUnsupported, "这个接入端只收不发"))
		return
	}
	timeout := c.SendTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	sctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	id, err := c.Sender.Send(sctx, p)
	if err != nil {
		var e *runeproto.Error
		if !errors.As(err, &e) {
			e = runeproto.Errorf(runeproto.CodeInternal, "%v", err)
		}
		c.logger().Warn("发消息失败", "account", p.Account, "chat", p.ChatType+":"+p.ChatID, "err", e)
		reply(nil, e)
		return
	}
	reply(runeproto.SendMessageResult{MessageID: id}, nil)
}

// Push 把一条平台消息交给 Ford，等 Ford 存好才返回。
//
// 没连上时会等着；推的过程中断线，重连后自动再推一次（Ford 按平台消息 id 去重，不会存两份）。
// m 里 platform 可以不填；chat_type、chat_id、message_id、account 必须填。
// 消息里的文件要先用 Upload 传给 Ford，parts 里只带 Upload 返回的 file。
func (c *Client) Push(ctx context.Context, m runeproto.Message) (runeproto.IngestResult, error) {
	var res runeproto.IngestResult
	if m.Platform == "" {
		m.Platform = c.Platform
	}
	if m.Type == "" {
		m.Type = runeproto.TypeMessageCreated
	}
	data, err := json.Marshal(m)
	if err != nil {
		return res, err
	}
	echo := "a-" + strconv.FormatInt(time.Now().UnixMilli(), 36) + "-" + strconv.FormatInt(c.echo.Add(1), 10)
	retry := 0
	for {
		s, err := c.waitSession(ctx)
		if err != nil {
			return res, err
		}
		f, err := s.request(ctx, runeproto.Frame{Op: runeproto.OpEvent, Echo: echo, Data: data})
		if errors.Is(err, errConnLost) {
			continue
		}
		if err != nil {
			return res, err
		}
		if !f.OK {
			e := runeproto.AsError(f.Err())
			if runeproto.Retryable(e.Code) && retry < 5 {
				retry++
				select {
				case <-time.After(time.Duration(retry) * time.Second):
				case <-ctx.Done():
					return res, ctx.Err()
				}
				continue
			}
			return res, e
		}
		if err := json.Unmarshal(f.Data, &res); err != nil {
			return res, fmt.Errorf("Ford 的回复解不开: %w", err)
		}
		return res, nil
	}
}

// httpBase 从 ws 地址算出 HTTP 地址（换协议、去掉路径）。
func (c *Client) httpBase() (*url.URL, error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "ws":
		u.Scheme = "http"
	case "wss":
		u.Scheme = "https"
	}
	u.Path, u.RawQuery, u.Fragment = "", "", ""
	return u, nil
}

func decodeReply(resp *http.Response, data any) error {
	var body struct {
		OK      bool            `json:"ok"`
		Code    int             `json:"code"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return fmt.Errorf("Ford 回的不是 JSON（%s）", resp.Status)
	}
	if !body.OK {
		return &runeproto.Error{Code: body.Code, Msg: body.Message}
	}
	return json.Unmarshal(body.Data, data)
}

// Upload 把一个文件传给 Ford，返回 Rune 的 file 对象，放进消息的 parts 里用。
// kind 是 image voice video file，Ford 据此算宽高、把语音转成 wav。
func (c *Client) Upload(ctx context.Context, kind, name, mimeType string, r io.Reader) (runeproto.File, error) {
	var f runeproto.File
	base, err := c.httpBase()
	if err != nil {
		return f, err
	}
	base.Path = "/v1/files"
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := mw.WriteField("kind", kind)
		if err == nil {
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, escapeQuotes(orDefault(name, "file"))))
			if mimeType != "" {
				h.Set("Content-Type", mimeType)
			} else {
				h.Set("Content-Type", "application/octet-stream")
			}
			var w io.Writer
			if w, err = mw.CreatePart(h); err == nil {
				_, err = io.Copy(w, r)
			}
		}
		if err == nil {
			err = mw.Close()
		}
		pw.CloseWithError(err)
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), pr)
	if err != nil {
		pr.Close()
		return f, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.httpClient().Do(req)
	if err != nil {
		pr.Close()
		return f, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusRequestEntityTooLarge {
		return f, ErrTooLarge
	}
	err = decodeReply(resp, &f)
	return f, err
}

func escapeQuotes(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "").Replace(s)
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// Download 取 Ford 上的一个文件（要发的消息里带的文件）。用完要 Close。
func (c *Client) Download(ctx context.Context, id string) (io.ReadCloser, error) {
	base, err := c.httpBase()
	if err != nil {
		return nil, err
	}
	base.Path = "/v1/files/" + url.PathEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		var ignored any
		if err := decodeReply(resp, &ignored); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("取文件 %s 失败: %s", id, resp.Status)
	}
	return resp.Body, nil
}
