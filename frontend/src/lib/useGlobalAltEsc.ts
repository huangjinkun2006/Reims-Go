import { useEffect } from 'react'
import { api } from '../wails'

/**
 * Alt+Esc always leaves borderless fullscreen, even when fullscreen was entered
 * through the menu or the global hotkey rather than the display overlay.
 */
export function useGlobalAltEsc() {
  useEffect(() => {
    const onAltEsc = (e: KeyboardEvent) => {
      if (e.altKey && e.key === 'Escape') {
        e.preventDefault()
        void api.ExitAppWindowFullscreen().catch((e) => console.warn('[fullscreen] set failed:', e))
      }
    }
    window.addEventListener('keydown', onAltEsc, true)
    return () => window.removeEventListener('keydown', onAltEsc, true)
  }, [])
}
