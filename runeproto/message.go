package runeproto

import "encoding/json"

// 事件种类。v0.1 只有 message.created，其余留好位置。
const (
	TypeMessageCreated = "message.created"
	TypeMessageEdited  = "message.edited"
	TypeMessageDeleted = "message.deleted"
)

// 聊天类型。
const (
	ChatPrivate = "private"
	ChatGroup   = "group"
	ChatChannel = "channel"
)

// 消息段类型。平台有、Rune 还没有的内容统一用 PartUnsupported。
const (
	PartText        = "text"
	PartMention     = "mention"
	PartImage       = "image"
	PartVoice       = "voice"
	PartVideo       = "video"
	PartFile        = "file"
	PartFace        = "face"
	PartUnsupported = "unsupported"
)

// Message 是一条扁平消息，也是数据库里的一行。
// 推给 bot 时去掉 Raw；存储时不带 Seq。
type Message struct {
	ID          string          `json:"id"`
	Seq         int64           `json:"seq,omitempty"` // 只在推送时填
	Type        string          `json:"type"`          // message.created
	Time        int64           `json:"time"`          // 毫秒
	Platform    string          `json:"platform"`
	Account     string          `json:"account"`
	ChatType    string          `json:"chat_type"` // private | group | channel
	ChatID      string          `json:"chat_id"`
	SenderID    string          `json:"sender_id"`
	SenderName  string          `json:"sender_name,omitempty"`
	MessageID   string          `json:"message_id"`
	ReplyTo     string          `json:"reply_to,omitempty"`
	Mentions    []string        `json:"mentions,omitempty"`
	MentionedMe bool            `json:"mentioned_me,omitempty"`
	Text        string          `json:"text"`
	Parts       []Part          `json:"parts"`
	Raw         json.RawMessage `json:"raw,omitempty"` // 只存不推
}

// ForBot 返回推给 bot 的副本：带上这个 bot 事件流里的 seq，去掉平台原始数据。
func (m Message) ForBot(seq int64) Message {
	m.Seq = seq
	m.Raw = nil
	return m
}

// Part 是一段内容：text mention image voice video file face unsupported。
type Part struct {
	Type   string `json:"type"`
	Text   string `json:"text,omitempty"`    // text、face、unsupported 的文字，mention 的显示名
	UserID string `json:"user_id,omitempty"` // mention 才有
	File   *File  `json:"file,omitempty"`    // image voice video file 才有
}

// File 是 Ford 里的一个文件。bot 凭 ID 取原件。
type File struct {
	ID         string `json:"id"`
	Mime       string `json:"mime,omitempty"`
	Size       int64  `json:"size,omitempty"`
	Name       string `json:"name,omitempty"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
	DurationMs int64  `json:"duration_ms,omitempty"`
	Transcript string `json:"transcript,omitempty"`
	Caption    string `json:"caption,omitempty"`
}
