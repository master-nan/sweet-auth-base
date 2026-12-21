import { ref } from 'vue'

export const taskRevision = ref(0)
export const reminderRevision = ref(0)
type Change = 'document' | 'receipt'
let channel: BroadcastChannel | undefined

function refresh(change: Change) {
  if (change === 'document') taskRevision.value++
  reminderRevision.value++
}

// Never broadcast the user, affected record, filters, or counts. Every tab
// reads its own authorized results. Receiving a signal must not echo it.
export function invalidateQueue(change: Change) {
  refresh(change)
  try {
    channel?.postMessage(change)
  } catch {
    // A browser communication failure must not turn a saved document into a failed save.
  }
}

export function connectQueue() {
  let timer: ReturnType<typeof setTimeout> | undefined
  let pending: Change | undefined
  function schedule(change: Change) {
    if (document.visibilityState === 'hidden') return
    if (pending !== 'document') pending = change
    if (timer !== undefined) return
    timer = setTimeout(() => {
      timer = undefined
      if (pending && document.visibilityState === 'visible') refresh(pending)
      pending = undefined
    }, 150)
  }
  const onVisible = () => schedule('document')
  document.addEventListener('visibilitychange', onVisible)
  let connection: BroadcastChannel | undefined
  try {
    connection = new BroadcastChannel('sweet-admin:document-queue')
    connection.onmessage = ({ data }) => {
      if (data === 'document' || data === 'receipt') schedule(data)
    }
    channel = connection
  } catch {
    // A restricted browser can still recheck when the tab becomes visible.
  }
  return () => {
    clearTimeout(timer)
    document.removeEventListener('visibilitychange', onVisible)
    if (connection === channel) channel = undefined
    connection?.close()
  }
}
