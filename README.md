# Rivermooter-Rune

Rivermooter 的消息协议。各平台的接入端（QQ、微信、Discord……）把平台消息转成 Rune 扁平消息推给 Rivermooter-Ford，Ford 存下来再推给各个 Rivermooter-Warden bot；bot 用 Rune 动作请 Ford 发消息、取文件，Ford 再交给接入端发出去。接入端是独立的小程序，可以装在任何机器上。

- 规范：[spec/v0.2.md](spec/v0.2.md)（草案）
- Go 包：[runeproto](runeproto)，Ford 和 Warden 共用

```sh
go get github.com/Rivermooter/Rune/runeproto
```

```go
import "github.com/Rivermooter/Rune/runeproto"

f, _ := runeproto.ActionFrame("turn-88-reply-1", runeproto.ActionSendMessage, runeproto.SendMessageParams{
	Platform: "qq", Account: "main", ChatType: runeproto.ChatGroup, ChatID: "123456789",
	Parts: []runeproto.Part{{Type: runeproto.PartText, Text: "已记下"}},
})
```

包名用 runeproto 而不是 rune，因为 rune 是 Go 的内置类型名。

## 其它部分

| 部分 | 作用 |
| --- | --- |
| [Rivermooter](https://github.com/Rivermooter/Rivermooter) | 总览、调研报告、架构 |
| Rivermooter-Ford | 消息中转平台，带 QQ 接入端 ford-onebot（私有仓库） |
| [Rivermooter-Warden](https://github.com/Rivermooter/Warden) | Go agent 底座 |
| Rivermooter-Hold | 沙箱环境（私有仓库） |

## 许可证

[MIT](LICENSE)
