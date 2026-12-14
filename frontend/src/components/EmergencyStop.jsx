import { Zap } from 'lucide-react'

export default function EmergencyStop({ onEmergencyStop }) {
  return (
    <button
      className="fixed bottom-4 right-4 bg-red-600 hover:bg-red-700 text-white px-6 py-3 rounded-full shadow-lg flex items-center gap-2 transition-all"
      onClick={onEmergencyStop}
    >
      <Zap size={20} />
      <span className="font-semibold">Emergency Stop</span>
    </button>
  )
}
