import '@testing-library/jest-dom'

// Node 25+ ships its own `localStorage` global, which is undefined unless Node is
// started with --localstorage-file and hides jsdom's. Always use jsdom's.
declare const jsdom: { window: Window }
Object.defineProperty(globalThis, 'localStorage', {
    value: jsdom.window.localStorage,
    configurable: true,
})
