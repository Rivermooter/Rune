package runeproto

import "encoding/json"

// WebSocket 帧的种类。bot 和接入端用同一套帧，只是连的地址不同：
// bot 连 /v1/ws，接入端连 /v1/adapter。
const (
	OpHello  = "hello"
	OpReady  = "ready"
	OpEvent  = "event"
	OpAck    = "ack"
	OpPing   = "ping"
	OpPong   = "pong"
	OpAction = "action"
	OpResult = "result"
)

// 动作。upload_file 和 get_file 走 HTTP（POST /v1/files、GET /v1/files/{id}）。
// bot 发给 Ford 的动作有全部五个；Ford 发给接入端的只有 send_message。
const (
	ActionSendMessage = "send_message"
	ActionUploadFile  = "upload_file"
	ActionGetFile     = "get_file"
	ActionGetMessage  = "get_message"
	ActionGetHistory  = "get_history"
)

// Frame 是 WebSocket 上的一帧，用 Op 区分。
type Frame struct {
	Op       string          `json:"op"`                 // hello ready event ack ping pong action result
	Version  string          `json:"version,omitempty"`  // hello 里带上自己实现的 Rune 版本，可以不填
	Token    string          `json:"token,omitempty"`    // hello
	LastSeq  int64           `json:"last_seq,omitempty"` // bot 的 hello
	Platform string          `json:"platform,omitempty"` // 接入端的 hello：管哪个平台
	Accounts []string        `json:"accounts,omitempty"` // 接入端的 hello：管哪些号；ready 里是 Ford 认下的号
	FromSeq  int64           `json:"from_seq,omitempty"`
	Resync   bool            `json:"resync,omitempty"`
	Seq      int64           `json:"seq,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"` // event 时是 Message，result 时是返回值
	Echo     string          `json:"echo,omitempty"` // 对上请求；bot 发的动作里同时是幂等键
	Action   string          `json:"action,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
	OK       bool            `json:"ok,omitempty"`
	Code     int             `json:"code,omitempty"`
	ErrorMsg string          `json:"message,omitempty"`
}

// EventFrame 把一条消息包成 event 帧。接入端推消息时还要设上 Echo。
func EventFrame(m Message) (Frame, error) {
	data, err := json.Marshal(m)
	if err != nil {
		return Frame{}, err
	}
	return Frame{Op: OpEvent, Data: data}, nil
}

// ActionFrame 把动作参数包成 action 帧。
func ActionFrame(echo, action string, params any) (Frame, error) {
	p, err := json.Marshal(params)
	if err != nil {
		return Frame{}, err
	}
	return Frame{Op: OpAction, Echo: echo, Action: action, Params: p}, nil
}

// ResultFrame 生成一个 result 帧：err 为空时成功并带上 data，否则带上错误码。
func ResultFrame(echo string, data any, err error) Frame {
	f := Frame{Op: OpResult, Echo: echo}
	if err != nil {
		e := AsError(err)
		f.Code, f.ErrorMsg = e.Code, e.Msg
		return f
	}
	f.OK = true
	if data != nil {
		b, merr := json.Marshal(data)
		if merr != nil {
			f.OK, f.Code, f.ErrorMsg = false, CodeInternal, merr.Error()
			return f
		}
		f.Data = b
	}
	return f
}

// Err 把失败的 result 帧换成 *Error；成功时返回 nil。
func (f Frame) Err() error {
	if f.OK {
		return nil
	}
	return &Error{Code: f.Code, Msg: f.ErrorMsg}
}

// SendMessageParams 是 send_message 的参数。
//
// bot 发给 Ford 时填前面几项，reply_to 用 Ford 的消息 id。
// Ford 转给接入端时会补上 reply_to_message_id（被回复那条在平台上的 id），
// parts 里的 file 也换成完整的文件信息，接入端凭 file.id 到 GET /v1/files/{id} 取内容。
type SendMessageParams struct {
	Platform         string `json:"platform"`
	Account          string `json:"account"`
	ChatType         string `json:"chat_type"`
	ChatID           string `json:"chat_id"`
	ChatParent       string `json:"chat_parent,omitempty"`
	ReplyTo          string `json:"reply_to,omitempty"`
	ReplyToMessageID string `json:"reply_to_message_id,omitempty"` // 只在 Ford 发给接入端时有
	Parts            []Part `json:"parts"`
}

// SendMessageResult 是 send_message 的返回值。接入端只回 message_id，Ford 回给 bot 时再加上 id。
type SendMessageResult struct {
	ID        string `json:"id,omitempty"`
	MessageID string `json:"message_id"`
}

// GetMessageParams 是 get_message 的参数。
type GetMessageParams struct {
	ID string `json:"id"`
}

// GetHistoryParams 是 get_history 的参数。
type GetHistoryParams struct {
	ChatID   string `json:"chat_id"`
	BeforeID string `json:"before_id,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

// IngestResult 是接入端推一条消息后 Ford 回的结果。
type IngestResult struct {
	ID        string `json:"id"`                  // Ford 给这条消息的 id
	Duplicate bool   `json:"duplicate,omitempty"` // 以前收过（按平台消息 id 判断），这次没再存
}
