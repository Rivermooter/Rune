// Package runeproto 是 Rivermooter-Rune 消息协议的 Go 定义，
// Rivermooter-Ford（消息中转平台）、Rivermooter-Warden（agent 底座）和各平台的接入端共用。
//
// 规范见仓库里的 spec/v0.2.md。包名不叫 rune，是因为 rune 是 Go 的内置类型名。
package runeproto

// Version 是本包实现的 Rune 协议版本。
const Version = "0.2"
