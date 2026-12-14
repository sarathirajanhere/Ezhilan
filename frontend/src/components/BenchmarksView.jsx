import { useState, useEffect } from 'react'
import { Clock, Play, BarChart3, RefreshCw } from 'lucide-react'

export default function BenchmarksView() {
  const [benchmarks, setBenchmarks] = useState([])
  const [results, setResults] = useState([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    fetch('http://127.0.0.1:8765/api/v1/benchmarks')
      .then((r) => r.json())
      .then((data) => setBenchmarks(data.benchmarks || []))
  }, [])

  const runBenchmark = async (id) => {
    setLoading(true)
    try {
      const res = await fetch(`http://127.0.0.1:8765/api/v1/benchmarks/${id}/run`, {
        method: 'POST',
      })
      const data = await res.json()
      setResults((prev) => [...prev, data])
    } catch (err) {
      console.error('Benchmark failed:', err)
    } finally {
      setLoading(false)
    }
  }

  const runAll = async () => {
    setLoading(true)
    for (const b of benchmarks) {
      await runBenchmark(b.id)
    }
    setLoading(false)
  }

  return (
    <div className="p-6 space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-bold text-white">Benchmark Laboratory</h1>
          <p className="text-slate-400 text-sm">Measure success rate, cost, speed — no unverified claims</p>
        </div>
        <button
          onClick={runAll}
          disabled={loading}
          className="bg-blue-600 hover:bg-blue-500 disabled:opacity-50 text-white px-4 py-2 rounded flex items-center gap-2 text-sm font-medium"
        >
          <RefreshCw size={16} /> Run All Benchmarks
        </button>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {benchmarks.map((b) => (
          <div key={b.id} className="bg-slate-800 border border-slate-700 rounded p-4">
            <div className="flex items-center justify-between mb-3">
              <h3 className="text-sm font-semibold text-white">{b.name}</h3>
              <span className="text-xs bg-slate-700 px-2 py-1 rounded text-slate-300">{b.difficulty}</span>
            </div>
            <p className="text-xs text-slate-400 mb-3">{b.description}</p>
            <div className="flex items-center justify-between">
              <span className="text-xs text-slate-500">{b.category}</span>
              <button
                onClick={() => runBenchmark(b.id)}
                disabled={loading}
                className="text-xs bg-blue-600 hover:bg-blue-500 text-white px-2 py-1 rounded"
              >
                <Play size={12} className="mr-1" /> Run
              </button>
            </div>
          </div>
        ))}
      </div>

      {results.length > 0 && (
        <div className="bg-slate-800 border border-slate-700 rounded p-4">
          <h3 className="text-sm font-semibold text-white mb-3 flex items-center gap-2">
            <BarChart3 size={16} className="text-slate-400" /> Results
          </h3>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b border-slate-700">
                  <th className="text-left pb-2 text-slate-400">Benchmark</th>
                  <th className="text-left pb-2 text-slate-400">Status</th>
                  <th className="text-left pb-2 text-slate-400">Duration</th>
                  <th className="text-left pb-2 text-slate-400">Cost</th>
                </tr>
              </thead>
              <tbody>
                {results.map((r, i) => (
                  <tr key={i} className="border-b border-slate-700/50">
                    <td className="py-2 text-slate-300">{r.benchmark_id || 'unknown'}</td>
                    <td className="py-2">
                      <span
                        className={`px-2 py-0.5 rounded text-xs ${
                          r.status === 'passed'
                            ? 'bg-green-900/20 text-green-400 border border-green-500/30'
                            : r.status === 'failed'
                              ? 'bg-red-900/20 text-red-400 border border-red-500/30'
                              : 'bg-slate-900/20 text-slate-400 border border-slate-600/30'
                        }`}
                      >
                        {r.status}
                      </span>
                    </td>
                    <td className="py-2 text-slate-300">{r.duration?.toFixed(2) || '—'}s</td>
                    <td className="py-2 text-slate-300">$${r.cost_usd?.toFixed(4) || '—'}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
