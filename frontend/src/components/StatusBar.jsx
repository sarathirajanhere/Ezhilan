import { Activity, Bot, ShieldAlert, Clock, Zap } from 'lucide-react'

const statusIcons = {
  connected: <Activity className="text-green-400" size={16} />,
  disconnected: <Bot className="text-red-500" size={16} />,
}

const stateIcons = {
  idle: <Clock className="text-slate-400" size={16} />,
  running: <Zap className="text-blue-400" size={16} />,
  approval: <ShieldAlert className="text-yellow-400" size={16} />,
}

export default function StatusBar({ wsStatus, pipelineState }) {
  return (
    <div className="h-10 bg-slate-800 border-b border-slate-700 flex items-center justify-between px-4 text-xs">
      <div className="flex items-center gap-3">
        <span>{statusIcons[wsStatus]}</span>
        <span className="text-slate-300">Gateway: {wsStatus}</span>
        <span>{stateIcons[pipelineState]}</span>
        <span className="text-slate-300">Pipeline: {pipelineState}</span>
      </div>
      <div className="text-slate-500">Ezhilan Agent Harness</div>
    </div>
  )
}
