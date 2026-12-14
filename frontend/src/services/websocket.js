export function createWebSocket(onMessage, onOpen, onClose) {
  const ws = new WebSocket('ws://127.0.0.1:8765/ws')
  ws.onopen = () => {
    if (onOpen) onOpen()
  }
  ws.onclose = () => {
    if (onClose) onClose()
    // Auto-reconnect with exponential backoff
    let delay = 1000
    const reconnect = () => {
      setTimeout(() => {
        try {
          const newWs = createWebSocket(onMessage, onOpen, onClose)
        } catch (e) {
          reconnect()
        }
      }, delay)
      delay = Math.min(delay * 2, 30000)
    }
    reconnect()
  }
  ws.onmessage = (event) => {
    if (onMessage) onMessage(JSON.parse(event.data))
  }
  return ws
}
