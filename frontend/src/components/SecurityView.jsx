import { useState, useEffect } from 'react'
import { ShieldAlert, RefreshCw } from 'lucide-react'

const severityColors = {
  critical: 'bg-red-900/20 text-red-400 border border-red-500/30',
  high: 'bg-orange-900/20 text-orange-400 border border-orange-500/30',
  medium: 'bg-amber-900/20 text-amber-400 border border-amber-500/30',
  low: 'bg-green-900/20 text-green-400 border border-green-500/30',
  info: 'bg-blue-900/20 text-blue-400 border border-blue-500/30',
}

export default function SecurityView() {
  const [findings, setFindings] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    fetch('http://127.0.0.1:8765/api/v1/security')
      .then((r) => r.json())
      .then((data) => setFindings(data.findings || []))
  }, [])

  const runScan = async () => {
    setLoading(true)
    try {
      await fetch('http://127.0.0.1:8765/api/v1/security/scan', { method: 'POST' })
    } catch (err) {
      console.error('Scan failed:', err)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-white">Security Guardian</h1>
          <p className="text-slate-400 text-sm">Secret detection, dangerous command scanning, permission auditing</p>
        </div>
        <button
          onClick={runScan}
          disabled={loading}
          className="bg-blue-600 hover:bg-blue-500 disabled:opacity-50 text-white px-4 py-2 rounded flex items-center gap-2 text-sm font-medium"
        >
          <ShieldAlert size={16} className="mr-1" />
          {loading ? 'Scanning...' : 'Run Security Scan'}
        </button>
      </div>

      {findings.length === 0 ? (
        <div className="bg-slate-800 border border-slate-700 rounded p-8 text-center">
          <ShieldAlert size={32} className="mx-auto mb-3 text-green-400" />
          <p className="text-green-400">No security findings — all clear</p>
        </div>
      ) : (
        <div className="bg-slate-800 border border-slate-700 rounded overflow-hidden">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-slate-700 bg-slate-800/50">
                <th className="text-left pb-2 text-slate-400">Severity</th>
                <th className="text-left pb-2 text-slate-400">Type</th>
                <th className="text-left pb-2 text-slate-400">File</th>
                <th className="text-left pb-2 text-slate-400">Line</th>
                <th className="text-left pb-2 text-slate-400">Description</th>
              </tr>
            </thead>
            <tbody>
              {findings.map((f) => (
                <tr key={f.id || Math.random()} className="border-b border-slate-700/50">
                  <td className="py-2">
                    <span
                      className={`px-2 py-0.5 rounded text-xs ${severityColors[f.severity || 'info']}`}
                    >
                      {f.severity || 'info'}
                    </span>
                  </td>
                  <td className="py-2 text-slate-300">{f.type || '—'}</td>
                  <td className="py-2 text-slate-400 text-xs font-mono">{f.file || '—'}</td>
                  <td className="py-2 text-slate-400 text-xs">{f.line || '—'}</td>
                  <td className="py-2 text-slate-300 text-sm">{f.description || '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}
