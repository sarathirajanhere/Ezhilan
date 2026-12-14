import { useState, useEffect, useRef } from 'react'
import { Activity, Bot, ShieldAlert, Clock, Zap, Send, Settings as SettingsIcon, Layout as LayoutIcon, ChevronLeft, ChevronRight } from 'lucide-react'
import LayoutComp from './components/Layout'
import StatusBar from './components/StatusBar'
import ConversationView from './components/ConversationView'
import TaskTimeline from './components/TaskTimeline'
import ApprovalCards from './components/ApprovalCards'
import EmergencyStop from './components/EmergencyStop'
import Settings from './components/Settings'
import BenchmarksView from './components/BenchmarksView'
import SkillsView from './components/SkillsView'
import SessionsView from './components/SessionsView'
import SecurityView from './components/SecurityView'

export default function App() {
  const [layout, setLayout] = useState('compact')
  const [wsStatus, setWsStatus] = useState('disconnected')
  const [pipelineState, setPipelineState] = useState('idle')
  const [messages, setMessages] = useState([])
  const [tasks, setTasks] = useState([])
  const [approvals, setApprovals] = useState([])
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [input, setInput] = useState('')
  const [activeView, setActiveView] = useState('chat')
  const wsRef = useRef(null)

  useEffect(() => {
    const ws = new WebSocket('ws://127.0.0.1:8765/ws')
    wsRef.current = ws
    ws.onopen = () => setWsStatus('connected')
    ws.onclose = () => {
      setWsStatus('disconnected')
      // Auto-reconnect
      setTimeout(() => {
        if (wsRef.current === ws) {
          const newWs = new WebSocket('ws://127.0.0.1:8765/ws')
          wsRef.current = newWs
          newWs.onopen = () => setWsStatus('connected')
          newWs.onmessage = (event) => {
            const data = JSON.parse(event.data)
            handleWSMessage(data)
          }
        }
      }, 3000)
    }
    ws.onmessage = (event) => {
      const data = JSON.parse(event.data)
      handleWSMessage(data)
    }
    return () => ws.close()
  }, [])

  const handleWSMessage = (data) => {
    if (data.type === 'message') {
      setMessages((prev) => [...prev, data.payload])
    } else if (data.type === 'task') {
      setTasks((prev) => [...prev, data.payload])
    } else if (data.type === 'approval') {
      setApprovals((prev) => [...prev, data.payload])
    } else if (data.type === 'pipeline') {
      setPipelineState(data.payload)
    }
  }

  const sendMessage = async (e) => {
    e.preventDefault()
    if (!input.trim()) return
    const userMsg = { role: 'user', content: input, timestamp: new Date().toISOString() }
    setMessages((prev) => [...prev, userMsg])
    setInput('')

    try {
      const res = await fetch('http://127.0.0.1:8765/api/v1/messages', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ content: input }),
      })
      if (!res.ok) throw new Error('send failed')
    } catch (err) {
      console.error('Failed to send message:', err)
    }
  }

  const approveAction = async (id) => {
    try {
      await fetch(`http://127.0.0.1:8765/api/v1/approvals/${id}/approve`, { method: 'POST' })
      setApprovals((prev) => prev.filter((a) => a.id !== id))
    } catch (err) {
      console.error('Failed to approve:', err)
    }
  }

  const denyAction = async (id) => {
    try {
      await fetch(`http://127.0.0.1:8765/api/v1/approvals/${id}/deny`, { method: 'POST' })
      setApprovals((prev) => prev.filter((a) => a.id !== id))
    } catch (err) {
      console.error('Failed to deny:', err)
    }
  }

  const emergencyStop = async () => {
    if (!window.confirm('Emergency stop? This will halt all running tasks.')) return
    try {
      await fetch('http://127.0.0.1:8765/api/v1/system/emergency-stop', { method: 'POST' })
      setPipelineState('idle')
    } catch (err) {
      console.error('Emergency stop failed:', err)
    }
  }

  return (
    <div className="h-screen flex flex-col bg-slate-900 text-slate-200">
      <StatusBar wsStatus={wsStatus} pipelineState={pipelineState} />
      <div className="flex-1 flex overflow-hidden">
        <LayoutComp layout={layout} setLayout={setLayout} />
        <div className="flex-1 flex flex-col overflow-hidden relative">
          {activeView === 'chat' && (
            <>
              <ConversationView messages={messages} />
              <form onSubmit={sendMessage} className="p-3 border-t border-slate-700 bg-slate-900/80">
                <div className="flex gap-2">
                  <input
                    value={input}
                    onChange={(e) => setInput(e.target.value)}
                    placeholder="Message Ezhilan..."
                    className="flex-1 bg-slate-800 border border-slate-600 rounded px-3 py-2 text-sm focus:outline-none focus:border-blue-500"
                  />
                  <button
                    type="submit"
                    disabled={!input.trim()}
                    className="bg-blue-600 hover:bg-blue-500 disabled:bg-slate-600 text-white px-4 py-2 rounded text-sm font-medium transition"
                  >
                    <Send size={16} className="mr-1" /> Send
                  </button>
                </div>
              </form>
              <TaskTimeline tasks={tasks} />
              <ApprovalCards approvals={approvals} onApprove={approveAction} onDeny={denyAction} />
            </>
          )}
          {activeView === 'benchmarks' && <BenchmarksView />}
          {activeView === 'skills' && <SkillsView />}
          {activeView === 'sessions' && <SessionsView />}
          {activeView === 'security' && <SecurityView />}
          <div className="absolute bottom-4 left-4 flex gap-1">
            <button
              onClick={() => setActiveView('chat')}
              className={`p-2 rounded text-slate-400 hover:text-white ${activeView === 'chat' ? 'bg-blue-600 text-white' : ''}`}
            >
              <Activity size={16} />
            </button>
            <button
              onClick={() => setActiveView('benchmarks')}
              className={`p-2 rounded text-slate-400 hover:text-white ${activeView === 'benchmarks' ? 'bg-blue-600 text-white' : ''}`}
            >
              <Clock size={16} />
            </button>
            <button
              onClick={() => setActiveView('skills')}
              className={`p-2 rounded text-slate-400 hover:text-white ${activeView === 'skills' ? 'bg-blue-600 text-white' : ''}`}
            >
              <Bot size={16} />
            </button>
            <button
              onClick={() => setActiveView('sessions')}
              className={`p-2 rounded text-slate-400 hover:text-white ${activeView === 'sessions' ? 'bg-blue-600 text-white' : ''}`}
            >
              <ShieldAlert size={16} />
            </button>
            <button
              onClick={() => setActiveView('security')}
              className={`p-2 rounded text-slate-400 hover:text-white ${activeView === 'security' ? 'bg-blue-600 text-white' : ''}`}
            >
              <Zap size={16} />
            </button>
          </div>
        </div>
      </div>
      <EmergencyStop onEmergencyStop={emergencyStop} />
      {settingsOpen && <Settings onClose={() => setSettingsOpen(false)} />}
    </div>
  )
}
