export default function ConversationView({ messages }) {
  return (
    <div className="flex-1 overflow-y-auto bg-slate-900/50 p-4 space-y-4 border-t border-slate-700/50">
      {messages.length === 0 ? (
        <div className="text-center text-slate-500 mt-20">
          No messages yet. Start a conversation with Ezhilan.
        </div>
      ) : (
        messages.map((msg, i) => (
          <div key={i} className={`flex gap-3 ${
            msg.role === 'user' ? 'flex-row-reverse' : ''
          }`}>
            <div
              className={`max-w-[80%] p-3 rounded-lg ${
                msg.role === 'user'
                  ? 'bg-blue-600 text-white'
                  : 'bg-slate-800 text-slate-200 border border-slate-700'
              }`}
            >
              <div className="text-xs text-slate-400 mb-1">
                {msg.role === 'user' ? 'You' : 'Ezhilan'}
              </div>
              <div className="text-sm">{msg.content || ''}</div>
            </div>
          </div>
        ))
      )}
    </div>
  )
}
