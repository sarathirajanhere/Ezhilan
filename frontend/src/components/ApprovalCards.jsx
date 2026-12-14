import { ShieldAlert } from 'lucide-react'

export default function ApprovalCards({ approvals, onApprove, onDeny }) {
  if (approvals.length === 0) return null

  return (
    <div className="h-48 bg-amber-900/20 border-t border-amber-500/30 p-4 overflow-y-auto relative">
      <div className="absolute top-2 left-4">
        <ShieldAlert className="text-amber-400" size={16} />
      </div>
      <div className="flex items-center gap-2 mb-3 pl-8">
        <span className="text-xs font-semibold text-amber-300 uppercase tracking-wider">
          Pending Approvals
        </span>
      </div>
      {approvals.map((approval, i) => (
        <div key={i} className="flex items-center gap-3 mb-2 p-2 bg-amber-900/50 rounded border border-amber-500/20">
          <span className="text-xs text-amber-200">{approval.title || 'Action required'}</span>
          <div className="ml-auto flex gap-2">
            <button
              className="px-2 py-1 bg-green-600 hover:bg-green-700 text-xs text-white rounded"
              onClick={() => onApprove(approval.id || i)}
            >
              Allow
            </button>
            <button
              className="px-2 py-1 bg-red-600 hover:bg-red-700 text-xs text-white rounded"
              onClick={() => onDeny(approval.id || i)}
            >
              Deny
            </button>
          </div>
        </div>
      ))}
    </div>
  )
}
