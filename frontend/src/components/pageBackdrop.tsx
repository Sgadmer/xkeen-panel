import { SceneBackdrop, StageProvider } from '@/components/themeScene'
import { cn } from '@/lib/utils'

// The page background. The refracting menu glass paints the same class again.
export function PageBackdrop({ className }: { className?: string }) {
    return <div aria-hidden className={cn('bg-page pointer-events-none fixed inset-0', className)} />
}

// For pages outside the panel (sign-in, setup): the theme's world, asking the router for nothing.
export function QuietWorld() {
    return <>
        <PageBackdrop className='-z-20' />
        <StageProvider section={0} pathname='' tone='good' quiet><SceneBackdrop /></StageProvider>
    </>
}
