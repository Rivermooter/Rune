package runeproto

import "encoding/json"

// WebSocket 帧的种类。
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

// v0.1 的动作。upload_file 和 get_file 走 HTTP（POST /v1/files、GET /v1/files/{id}）。
const (
	ActionSendMessage = "send_message"
	ActionUploadFile  = "upload_file"
	ActionGetFile     = "get_file"
	ActionGetMessage  = "get_message"
	ActionGetHistory  = "get_history"
)

// Frame 是 WebSocket 上的一帧，用 Op 区分。
type Frame struct {
	Op       string          `json:"op"` // hello ready event ack ping pong action result
	Token    string          `json:"token,omitempty"`
	LastSeq  int64           `json:"last_seq,omitempty"`
	FromSeq  int64           `json:"from_seq,omitempty"`
	Resync   bool            `json:"resync,omitempty"`
	Seq      int64           `json:"seq,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"` // event 时是 Message，result 时是返回值
	Echo     string          `json:"echo,omitempty"` // 同时是幂等键
	Action   string          `json:"action,omitempty"`
	Params   json.RawMessage `json:"params,omitempty"`
	OK       bool            `json:"ok,omitempty"`
	Code     int             `json:"code,omitempty"`
	ErrorMsg string          `json:"message,omitempty"`
}

// EventFrame 把一条消息包成 event 帧。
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

// SendMessageParams 是 send_message 的参数。
type SendMessageParams struct {
	Platform string `json:"platform"`
	Account  string `json:"account"`
	ChatType string `json:"chat_type"`
	ChatID   string `json:"chat_id"`
	ReplyTo  string `json:"reply_to,omitempty"`
	Parts    []Part `json:"parts"`
}

// SendMessageResult 是 send_message 的返回值。
type SendMessageResult struct {
	ID        string `json:"id"`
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
