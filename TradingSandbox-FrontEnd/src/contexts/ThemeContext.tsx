import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react'

type Theme = 'light' | 'dark' | 'system'
type ResolvedTheme = 'light' | 'dark'

interface ThemeContextType {
    theme: Theme
    resolvedTheme: ResolvedTheme
    setTheme: (t: Theme) => void
}

const ThemeContext = createContext<ThemeContextType>({
    theme: 'system',
    resolvedTheme: 'dark',
    setTheme: () => {}
})

function getSystemTheme(): ResolvedTheme {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

function resolve(theme: Theme): ResolvedTheme {
    return theme === 'system' ? getSystemTheme() : theme
}

export function ThemeProvider({ children }: { children: ReactNode }) {
    const [theme, setThemeState] = useState<Theme>(() => {
        const saved = localStorage.getItem('theme') as Theme | null
        if (saved === 'light' || saved === 'dark' || saved === 'system') return saved
        return 'system'
    })

    const [resolvedTheme, setResolvedTheme] = useState<ResolvedTheme>(() => resolve(theme))

    // Apply CSS class and persist whenever theme or resolved theme changes
    useEffect(() => {
        const resolved = resolve(theme)
        setResolvedTheme(resolved)
        document.documentElement.classList.toggle('dark', resolved === 'light')
        localStorage.setItem('theme', theme)
    }, [theme])

    // Listen for OS theme changes when in system mode
    useEffect(() => {
        if (theme !== 'system') return

        const mq = window.matchMedia('(prefers-color-scheme: dark)')
        const handler = () => {
            const resolved = getSystemTheme()
            setResolvedTheme(resolved)
            document.documentElement.classList.toggle('dark', resolved === 'light')
        }
        mq.addEventListener('change', handler)
        return () => mq.removeEventListener('change', handler)
    }, [theme])

    const setTheme = useCallback((t: Theme) => setThemeState(t), [])

    return (
        <ThemeContext.Provider value={{ theme, resolvedTheme, setTheme }}>
            {children}
        </ThemeContext.Provider>
    )
}

export function useTheme() {
    return useContext(ThemeContext)
}
