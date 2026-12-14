import { Clock } from 'lucide-react'

const statusColors = {
  pending: 'bg-yellow-500/20 text-yellow-400 border border-yellow-500/30',
  running: 'bg-blue-500/20 text-blue-400 border border-blue-500/30',
  completed: 'bg-green-500/20 text-green-400 border border-green-500/30',
  failed: 'bg-red-500/20 text-red-400 border border-red-500/30',
}

export default function TaskTimeline({ tasks }) {
  return (
    <div className="h-48 bg-slate-800 border-t border-slate-700 p-4 overflow-y-auto">
      <div className="flex items-center gap-2 mb-3">
        <Clock size={14} className="text-slate-500" />
        <span className="text-xs font-semibold text-slate-300 uppercase tracking-wider">Tasks</span>
      </div>
      {tasks.length === 0 ? (
        <div className="text-xs text-slate-500">No tasks</div>
      ) : (
        tasks.slice().reverse().map((task, i) => (
          <div key={i} className="flex items-center gap-2 mb-2">
            <span
              className={`px-2 py-0.5 rounded text-xs border ${statusColors[task.status] || statusColors.pending}`}
            >
              {task.status}
            </span>
            <span className="text-xs text-slate-300 truncate">{task.name || 'Untitled'}</span>
          </div>
        ))
      )}
    </div>
  )
}
