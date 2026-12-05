import { useEffect, useState } from 'react'
import { configureBoneyard, registerBones } from 'boneyard-js/react'

let registered = false

export function initBoneyardRegistry() {
  if (registered) return
  registered = true

  configureBoneyard({
    color: '#E5DEC2',
    darkColor: '#1E2722',
    animate: 'shimmer',
    shimmerColor: '#FAF4DF',
    darkShimmerColor: '#2A3630',
    speed: '1.8s',
  })

  registerBones({
    'pool-hero': {
      breakpoints: {
        375: {
          name: 'pool-hero',
          viewportWidth: 375,
          width: 343,
          height: 184,
          bones: [
            [0, 0, 100, 184, 24, true],
            [6, 20, 45, 16, 8],
            [6, 48, 70, 34, 10],
            [6, 98, 88, 12, 6],
            [6, 124, 88, 42, 12],
          ],
        },
        1024: {
          name: 'pool-hero',
          viewportWidth: 1024,
          width: 960,
          height: 172,
          bones: [
            [0, 0, 100, 172, 24, true],
            [4, 24, 28, 16, 8],
            [4, 52, 42, 36, 10],
            [4, 104, 54, 14, 7],
            [72, 46, 24, 46, 12],
            [72, 104, 24, 38, 12],
          ],
        },
      },
    },
    'account-card': {
      breakpoints: {
        375: {
          name: 'account-card',
          viewportWidth: 375,
          width: 343,
          height: 236,
          bones: [
            [0, 0, 100, 236, 24, true],
            [6, 18, 52, 20, 8],
            [6, 48, 36, 14, 6],
            [6, 82, 88, 12, 6],
            [6, 110, 88, 12, 6],
            [6, 142, 42, 22, 9999],
            [6, 180, 88, 38, 12],
          ],
        },
        1024: {
          name: 'account-card',
          viewportWidth: 1024,
          width: 320,
          height: 236,
          bones: [
            [0, 0, 100, 236, 24, true],
            [6, 18, 55, 20, 8],
            [6, 48, 40, 14, 6],
            [6, 82, 88, 12, 6],
            [6, 110, 88, 12, 6],
            [6, 142, 44, 22, 9999],
            [6, 180, 88, 38, 12],
          ],
        },
      },
    },
    'monitor-grid': {
      breakpoints: {
        375: {
          name: 'monitor-grid',
          viewportWidth: 375,
          width: 343,
          height: 280,
          bones: [
            [0, 0, 100, 280, 24, true],
            [5, 20, 48, 20, 8],
            [5, 56, 90, 68, 14],
            [5, 140, 90, 110, 14],
          ],
        },
        1024: {
          name: 'monitor-grid',
          viewportWidth: 1024,
          width: 960,
          height: 260,
          bones: [
            [0, 0, 100, 260, 24, true],
            [3, 20, 32, 20, 8],
            [3, 56, 45, 86, 14],
            [52, 56, 45, 86, 14],
            [3, 160, 94, 72, 14],
          ],
        },
      },
    },
  })
}

export function useSkeletonAnimate(): 'shimmer' | 'solid' {
  const [reduced, setReduced] = useState(() =>
    typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )

  useEffect(() => {
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)')
    const onChange = () => setReduced(mq.matches)
    mq.addEventListener('change', onChange)
    return () => mq.removeEventListener('change', onChange)
  }, [])

  return reduced ? 'solid' : 'shimmer'
}
