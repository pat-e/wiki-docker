import { createContext, useContext } from 'react'

/** Opens the viewer on the image node at a document position. Only read-only views provide it. */
const ImageLightboxContext = createContext<((pos: number) => void) | null>(null)
export const ImageLightboxProvider = ImageLightboxContext.Provider
export const useOpenImage = () => useContext(ImageLightboxContext)
