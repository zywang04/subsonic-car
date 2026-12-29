// Playwright 1.66 forces Chromium pages to stay visible even in inactive tabs.
// Emulation is scoped to the session that enabled it, so a new CDP session
// cannot undo it. Keep this version-specific hook outside the shipped player.
// Never fake visibilityState: the demo must observe a genuine browser event.
export async function naturalFocus(page) {
  const session = page._connection?.toImpl?.(page)?.delegate?._mainFrameSession?._client
  if (!session?.send) return false
  try {
    await session.send('Emulation.setFocusEmulationEnabled', { enabled: false })
    return true
  } catch { return false }
}
