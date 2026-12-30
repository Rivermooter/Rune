# Rivermooter-Rune

Rivermooter 的消息协议。平台消息经 Rivermooter-Ford 转成 Rune 扁平消息，推给各个 Rivermooter-Warden bot；bot 用 Rune 动作请 Ford 发消息、取文件。

- 规范：[spec/v0.1.md](spec/v0.1.md)（草案）
- Go 包：[runeproto](runeproto)，Ford 和 Warden 共用

```sh
go get github.com/Rivermooter/Rune/runeproto
```

```go
import "github.com/Rivermooter/Rune/runeproto"

f, _ := runeproto.ActionFrame("turn-88-reply-1", runeproto.ActionSendMessage, runeproto.SendMessageParams{
	Platform: "qq", Account: "bot-meeting", ChatType: runeproto.ChatGroup, ChatID: "g_7F3A",
	Parts: []runeproto.Part{{Type: runeproto.PartText, Text: "已记下"}},
})
```

包名用 runeproto 而不是 rune，因为 rune 是 Go 的内置类型名。

## 其它部分

| 部分 | 作用 |
| --- | --- |
| [Rivermooter](https://github.com/Rivermooter/Rivermooter) | 总览、调研报告、架构 |
| Rivermooter-Ford | 消息中转平台（未开始） |
| Rivermooter-Warden | Go agent 底座（未开始） |
| Rivermooter-Hold | 沙箱环境（未开始） |

## 许可证

[MIT](LICENSE)
