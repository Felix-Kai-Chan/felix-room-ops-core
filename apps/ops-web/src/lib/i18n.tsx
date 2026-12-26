import { createContext, useContext, useMemo, useState, type ReactNode } from 'react'

export type Lang = 'zh' | 'en'

interface I18nValue {
  lang: Lang
  setLang: (lang: Lang) => void
  toggle: () => void
  tr: (en: string, zh: string) => string
}

const KEY = 'ops-web.lang.v1'
const Ctx = createContext<I18nValue>({
  lang: 'zh',
  setLang: () => undefined,
  toggle: () => undefined,
  tr: (_en, zh) => zh,
})

export function LanguageProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(() => {
    const saved = localStorage.getItem(KEY)
    return saved === 'en' || saved === 'zh' ? saved : 'zh'
  })
  const value = useMemo<I18nValue>(() => {
    const setLang = (next: Lang) => {
      localStorage.setItem(KEY, next)
      setLangState(next)
    }
    return {
      lang,
      setLang,
      toggle: () => setLang(lang === 'zh' ? 'en' : 'zh'),
      tr: (en, zh) => (lang === 'zh' ? zh : en),
    }
  }, [lang])
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useI18n() {
  return useContext(Ctx)
}
