import { ref } from "vue";
import { en, type Messages } from "../i18n/en";
import { ptBR } from "../i18n/pt-BR";
import { es } from "../i18n/es";

export type Locale = "en" | "pt-BR" | "es";

const STORAGE_KEY = "drydock:locale";

const dictionaries: Record<Locale, Messages> = {
  en,
  "pt-BR": ptBR,
  es,
};

function detectInitialLocale(): Locale {
  if (typeof window === "undefined") return "en";
  const saved = window.localStorage.getItem(STORAGE_KEY) as Locale | null;
  if (saved && saved in dictionaries) return saved;
  const nav = (window.navigator.language || "en").toLowerCase();
  if (nav.startsWith("pt")) return "pt-BR";
  if (nav.startsWith("es")) return "es";
  return "en";
}

const currentLocale = ref<Locale>(detectInitialLocale());

export function useI18n() {
  function setLocale(next: Locale) {
    currentLocale.value = next;
    if (typeof window !== "undefined") {
      window.localStorage.setItem(STORAGE_KEY, next);
    }
  }

  function t<S extends keyof Messages, K extends keyof Messages[S]>(
    section: S,
    key: K,
    params?: Record<string, string | number>
  ): string {
    let text = dictionaries[currentLocale.value][section][key] as string;
    if (params) {
      for (const [k, v] of Object.entries(params)) {
        text = text.replace(`{${k}}`, String(v));
      }
    }
    return text;
  }

  return {
    locale: currentLocale,
    setLocale,
    t,
  };
}
