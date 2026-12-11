import { useEffect, useState } from 'react'

/** True once the viewport is wide enough for the two-column layouts. */
export function useWide(query = '(min-width: 1024px)'): boolean {
  const [wide, setWide] = useState(() => window.matchMedia(query).matches)

  useEffect(() => {
    const mq = window.matchMedia(query)
    const onChange = () => setWide(mq.matches)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [query])

  return wide
}
