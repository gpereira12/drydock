import { ref } from "vue";

export type ThemeMode = "system" | "light" | "dark";

const STORAGE_KEY = "drydock:theme";

function loadInitialTheme(): ThemeMode {
  if (typeof window === "undefined") return "system";
  const saved = window.localStorage.getItem(STORAGE_KEY) as ThemeMode | null;
  if (saved === "system" || saved === "light" || saved === "dark") return saved;
  return "system";
}

const themeMode = ref<ThemeMode>(loadInitialTheme());

function applyTheme(mode: ThemeMode) {
  if (typeof document === "undefined") return;
  const prefersDark =
    typeof window !== "undefined" &&
    window.matchMedia("(prefers-color-scheme: dark)").matches;
  const resolved = mode === "system" ? (prefersDark ? "dark" : "light") : mode;

  const root = document.documentElement;
  root.classList.remove("dark", "light");
  root.classList.add(resolved);
}

if (typeof window !== "undefined") {
  applyTheme(themeMode.value);
  window
    .matchMedia("(prefers-color-scheme: dark)")
    .addEventListener("change", () => {
      if (themeMode.value === "system") {
        applyTheme("system");
      }
    });
}

export function useTheme() {
  function setTheme(next: ThemeMode) {
    themeMode.value = next;
    if (typeof window !== "undefined") {
      window.localStorage.setItem(STORAGE_KEY, next);
    }
    applyTheme(next);
  }

  return {
    themeMode,
    setTheme,
  };
}
