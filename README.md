# Rivermooter-Rune

> 这是 [Rivermooter](https://github.com/Rivermooter/Rivermooter) 的一部分。整体架构、已定的事和待办见[交接文档](https://github.com/Rivermooter/Rivermooter/blob/main/HANDOFF.md)。

Rivermooter 的消息协议。各平台的接入端（QQ、微信、Discord……）把平台消息转成 Rune 扁平消息推给 Rivermooter-Ford，Ford 存下来再推给各个 Rivermooter-Warden bot；bot 用 Rune 动作请 Ford 发消息、取文件，Ford 再交给接入端发出去。接入端按平台分成独立的小程序，各自一个仓库，默认命名为 `Ford-<平台>`（Ford-QQ、以后的 Ford-WeChat、Ford-Discord），可以装在任何机器上。

- 规范：[spec/v0.2.md](spec/v0.2.md)（草案）
- Go 包：[runeproto](runeproto)，Ford、接入端和 Warden 共用
- Go 包：[adapter](adapter)，写接入端用：连 Ford、断线重连、推消息、传文件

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
| Rivermooter-Ford | 消息中转平台（私有仓库） |
| Rivermooter-Ford-QQ | 默认 QQ 接入端 `ford-qq`，使用 QQ 官方机器人 |
| Rivermooter-Ford-QQ-NapCat | OneBot v11 接入端 `ford-qq-napcat`，暂缓开发 |
| [Rivermooter-Warden](https://github.com/Rivermooter/Warden) | Go agent 底座 |
| Rivermooter-Hold | 沙箱环境（私有仓库） |

## 许可证

[MIT](LICENSE)
