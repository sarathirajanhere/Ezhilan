import { useState, useEffect } from 'react'
import { Bot, RefreshCw, Play } from 'lucide-react'

export default function SkillsView() {
  const [skills, setSkills] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    fetch('http://127.0.0.1:8765/api/v1/skills')
      .then((r) => r.json())
      .then((data) => setSkills(data.skills || []))
  }, [])

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-white">Agent Skill Factory</h1>
          <p className="text-slate-400 text-sm">Extract reusable workflows from successful sessions</p>
        </div>
        <button
          className="bg-blue-600 hover:bg-blue-500 text-white px-4 py-2 rounded flex items-center gap-2 text-sm font-medium"
          onClick={() => setLoading(true)}
        >
          <RefreshCw size={16} /> Refresh
        </button>
      </div>

      {skills.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded p-8 text-center">
          <p className="text-slate-400">No skills yet. Execute tasks in the CLI to auto-extract skills.</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
          {skills.map((s) => (
            <div key={s.id} className="bg-slate-800 border border-slate-700 rounded p-4">
              <div className="flex items-center justify-between mb-2">
                <h3 className="text-sm font-semibold text-white">{s.name || s.id}</h3>
                <span
                  className={`text-xs px-2 py-1 rounded ${
                    s.status === 'validated'
                      ? 'bg-green-900/20 text-green-400 border border-green-500/30'
                      : s.status === 'draft'
                        ? 'bg-amber-900/20 text-amber-400 border border-amber-500/30'
                        : 'bg-slate-900/20 text-slate-400 border border-slate-600/30'
                  }`}
                >
                  {s.status}
                </span>
              </div>
              <p className="text-xs text-slate-400 mb-3">{s.description || 'No description'}</p>
              <div className="flex items-center justify-between text-xs text-slate-500">
                <span>Uses: {s.usage_count || 0}</span>
                <span>Success: {(s.success_rate || 0) * 100}%</span>
              </div>
              <div className="mt-3 flex gap-2">
                <button
                  className="flex-1 bg-blue-600 hover:bg-blue-500 text-white py-1 px-2 rounded text-xs"
                  onClick={() => {}}
                >
                  <Play size={12} className="mr-1" /> Use
                </button>
                <button
                  className="bg-slate-700 hover:bg-slate-600 text-white py-1 px-2 rounded text-xs"
                  onClick={() => {}}
                >
                  Validate
                </button>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
