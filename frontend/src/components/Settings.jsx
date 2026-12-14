import { useState } from 'react'
import { ChevronLeft } from 'lucide-react'

export default function Settings({ onClose }) {
  const [tab, setTab] = useState('general')

  return (
    <div className="fixed inset-0 bg-slate-900/90 backdrop-blur z-50 flex flex-col">
      <div className="p-4 border-b border-slate-700 flex items-center justify-between">
        <button
          onClick={onClose}
          className="flex items-center gap-2 text-slate-400 hover:text-white"
        >
          <ChevronLeft size={20} /> Back
        </button>
        <span className="text-lg font-semibold">Settings</span>
      </div>
      <div className="flex-1 overflow-y-auto p-4 space-y-6">
        <div>
          <h3 className="text-sm font-semibold text-slate-300 mb-4 uppercase tracking-wider">
            Model
          </h3>
          <div className="space-y-2">
            <div className="flex items-center justify-between p-3 bg-slate-800 rounded border border-slate-700">
              <span className="text-sm text-slate-300">Provider</span>
              <span className="text-xs text-slate-500">OpenAI / Anthropic</span>
            </div>
            <div className="flex items-center justify-between p-3 bg-slate-800 rounded border border-slate-700">
              <span className="text-sm text-slate-300">Model</span>
              <span className="text-xs text-slate-500">Auto-selected</span>
            </div>
          </div>
        </div>
        <div>
          <h3 className="text-sm font-semibold text-slate-300 mb-4 uppercase tracking-wider">
            Permissions
          </h3>
          <div className="space-y-2">
            <div className="flex items-center gap-3 p-3 bg-slate-800 rounded border border-slate-700">
              <input
                type="checkbox"
                className="rounded text-amber-500 focus:ring-amber-500"
                defaultChecked
              />
              <label className="text-sm text-slate-300">Require approval for file writes</label>
            </div>
            <div className="flex items-center gap-3 p-3 bg-slate-800 rounded border border-slate-700">
              <input
                type="checkbox"
                className="rounded text-amber-500 focus:ring-amber-500"
                defaultChecked
              />
              <label className="text-sm text-slate-300">Require approval for shell commands</label>
            </div>
          </div>
        </div>
        <div>
          <h3 className="text-sm font-semibold text-slate-300 mb-4 uppercase tracking-wider">
            Memory
          </h3>
          <div className="p-3 bg-slate-800 rounded border border-slate-700">
            <p className="text-xs text-slate-400">Session transcripts saved as JSONL under .ezhilan/sessions/</p>
          </div>
        </div>
      </div>
    </div>
  )
}
