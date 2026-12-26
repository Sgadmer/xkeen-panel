import type { CSSProperties } from 'react'
import { useLook } from '@/lib/theme'
import { cn } from '@/lib/utils'

// Spread evenly but not in rows; the same on every render.
const spread = (index: number, step: number) => ((index + 1) * step) % 1

function piece(index: number) {
    return {
        '--x': `${(spread(index, 0.618) * 100).toFixed(1)}%`,
        '--y': `${(spread(index, 0.414) * 100).toFixed(1)}%`,
        '--r': spread(index, 0.732).toFixed(2),
    } as CSSProperties
}

// The page background with the scene of the chosen theme. Everything moving is
// drawn by the theme's stylesheet; the elements here only give it something to draw on.
export function PageBackdrop({ className }: { className?: string }) {
    const { theme } = useLook()
    return (
        <div aria-hidden className={cn('bg-page pointer-events-none fixed inset-0', className)}>
            {!!theme.pieces && (
                <div className='scene'>
                    <b /><b /><b /><b />
                    {Array.from({ length: theme.pieces }, (_, i) => <i key={i} style={piece(i)} />)}
                </div>
            )}
        </div>
    )
}
