export const API_BASE = 'http://127.0.0.1:8765/api/v1'

export async function request(path, options = {}) {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: {
      'Content-Type': 'application/json',
      ...options.headers,
    },
    ...options,
  })
  if (!res.ok) {
    throw new Error(`API error: ${res.status}`)
  }
  return res.json()
}

export function sendMessage(content) {
  return request('/messages', {
    method: 'POST',
    body: JSON.stringify({ content }),
  })
}

export function getTasks() {
  return request('/tasks')
}

export function approveAction(id) {
  return request(`/approvals/${id}/approve`, { method: 'POST' })
}

export function denyAction(id) {
  return request(`/approvals/${id}/deny`, { method: 'POST' })
}
