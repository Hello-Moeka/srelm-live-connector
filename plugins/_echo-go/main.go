package main

import (
  "fmt"
  "os"

  "lockchain-base/internal/ipc"
)

func main() {
  // 握手：启动即 ready
  fmt.Fprintln(os.Stdout, `{"v":1,"type":"ready","id":"r1","payload":{"plugin":"_echo-go","version":"0.1.0"}}`)
  _ = ipc.ScanLines(os.Stdin, func(m ipc.Message) error {
    switch m.Type {
    case "hello":
      return nil
    case "event":
      return ipc.Encode(os.Stdout, ipc.Message{Type: "action", ID: m.ID, Payload: ipc.MustPayload(map[string]any{"action": "echo"})})
    case "ping":
      return ipc.Encode(os.Stdout, ipc.Message{Type: "pong", ID: m.ID})
    case "shutdown":
      os.Exit(0)
    }
    return nil
  })
}
