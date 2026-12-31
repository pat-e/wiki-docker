import { createContext, useContext } from 'react'

/** Node views render inside the editor's React tree, so they can read which page they belong to. */
const PageIdContext = createContext<string | null>(null)
export const PageIdProvider = PageIdContext.Provider
export const usePageId = () => useContext(PageIdContext)
