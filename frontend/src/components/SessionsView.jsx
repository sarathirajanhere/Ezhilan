import { useState, useEffect } from 'react'
import { Bot, RefreshCw } from 'lucide-react'

export default function SessionsView() {
  const [sessions, setSessions] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    fetch('http://127.0.0.1:8765/api/v1/sessions')
      .then((r) => r.json())
      .then((data) => setSessions(data.sessions || []))
  }, [])

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-white">Session Management</h1>
          <p className="text-slate-400 text-sm">Persistent session transcripts and checkpoints</p>
        </div>
        <button
          className="bg-blue-600 hover:bg-blue-500 text-white px-4 py-2 rounded flex items-center gap-2 text-sm font-medium"
          onClick={() => setLoading(true)}
        >
          <RefreshCw size={16} /> Refresh
        </button>
      </div>

      {sessions.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded p-8 text-center">
          <Bot size={32} className="mx-auto mb-3 text-slate-600" />
          <p className="text-slate-400">No sessions yet. Start a session with: <code className="text-blue-400">ezhilan --cmd run</code></p>
        </div>
      ) : (
        <div className="bg-slate-800 border border-slate-700 rounded overflow-hidden">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-slate-700 bg-slate-800/50">
                <th className="text-left pb-2 text-slate-400">Session ID</th>
                <th className="text-left pb-2 text-slate-400">Status</th>
                <th className="text-left pb-2 text-slate-400">Messages</th>
                <th className="text-left pb-2 text-slate-400">Last Activity</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((s) => (
                <tr key={s.id} className="border-b border-slate-700/50 hover:bg-slate-700/30">
                  <td className="py-2 text-slate-300 font-mono">{s.id}</td>
                  <td className="py-2">
                    <span className="px-2 py-0.5 rounded text-xs bg-green-900/20 text-green-400 border border-green-500/30">
                      Active
                    </span>
                  </td>
                  <td className="py-2 text-slate-300">{s.message_count || 0}</td>
                  <td className="py-2 text-slate-400 text-xs">{s.last_activity || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
