import { Layout as LayoutIcon, ChevronLeft, ChevronRight } from 'lucide-react'

export default function Layout({ layout, setLayout }) {
  return (
    <div className="w-64 bg-slate-800 border-r border-slate-700 flex flex-col p-4 gap-4">
      <div className="flex items-center gap-2">
        <LayoutIcon size={20} className="text-slate-400" />
        <span className="text-sm font-semibold text-slate-200">Ezhilan</span>
      </div>
      <button
        onClick={() => setLayout(layout === 'compact' ? 'expanded' : 'compact')}
        className="flex items-center gap-2 px-3 py-2 bg-slate-700 hover:bg-slate-600 rounded text-sm"
      >
        {layout === 'compact' ? (
          <ChevronRight size={16} />
        ) : (
          <ChevronLeft size={16} />
        )}
        <span>{layout === 'compact' ? 'Expand' : 'Compact'}</span>
      </button>
      <div className="mt-auto text-xs text-slate-500">
        v0.1.0<br />Phase D: Web Dashboard
      </div>
    </div>
  )
}
