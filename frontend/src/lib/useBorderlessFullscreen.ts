import { useCallback, useEffect, useRef, useState } from 'react'
import { api } from '../wails'

/**
 * Borderless fullscreen for a running VM's embedded display.
 *
 * On Linux the VM screen is rendered inside the main application window, so a
 * true borderless fullscreen requires the Wails window itself to enter EWMH
 * fullscreen (WindowFullscreen). This hook keeps that host window state in sync
 * with the frontend overlay, and exits on Alt+Esc (plain Esc also works as a
 * fallback since some desktop environments reserve Alt+Esc for window switching).
 */
export function useBorderlessFullscreen(driverID: string, name: string) {
  const [fullscreen, setFullscreen] = useState(false)
  const fullscreenRef = useRef(false)
  const busy = useRef(false)

  const setMode = useCallback(async (enable: boolean) => {
    if (busy.current) return
    busy.current = true
    try {
      const state = await api.SetVMFullscreen(driverID, name, enable)
      fullscreenRef.current = state
      setFullscreen(state)
    } catch {
      // Still toggle the frontend overlay if the window call fails so the user
      // can always get back out with Alt+Esc.
      fullscreenRef.current = enable
      setFullscreen(enable)
    } finally {
      busy.current = false
    }
  }, [driverID, name])

  const enter = useCallback(() => { void setMode(true) }, [setMode])
  const exit = useCallback(() => { void setMode(false) }, [setMode])
  const toggle = useCallback(() => {
    if (fullscreenRef.current) exit()
    else enter()
  }, [enter, exit])

  useEffect(() => {
    if (!fullscreen) return
    const onKey = (e: KeyboardEvent) => {
      if ((e.altKey && e.key === 'Escape') || e.key === 'Escape') {
        e.preventDefault()
        e.stopPropagation()
        exit()
      }
    }
    // Capture phase so Alt+Esc is consumed before noVNC forwards keys to the guest.
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [fullscreen, exit])

  // Never leave the host window stuck in fullscreen when leaving the detail page.
  useEffect(() => () => {
    if (fullscreenRef.current) void api.SetVMFullscreen(driverID, name, false).catch((e) => console.warn('[fullscreen] set failed:', e))
  }, [driverID, name])

  return { fullscreen, enter, exit, toggle }
}
