import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import {
  defaultEditorPreferences,
  EDITOR_FONT_SIZES,
  EditorPreferencesContext,
  type EditorFontSize,
  type EditorPreferences,
} from "./editorPreferencesContext";

const STORAGE_KEY = "querylens.editor";

function readStoredPreferences(): EditorPreferences {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) {
      return defaultEditorPreferences;
    }

    const stored = JSON.parse(raw) as Partial<EditorPreferences>;
    const fontSize = EDITOR_FONT_SIZES.includes(stored.fontSize as EditorFontSize)
      ? (stored.fontSize as EditorFontSize)
      : defaultEditorPreferences.fontSize;

    return {
      fontSize,
      wrap: typeof stored.wrap === "boolean" ? stored.wrap : defaultEditorPreferences.wrap,
    };
  } catch {
    return defaultEditorPreferences;
  }
}

export function EditorPreferencesProvider({ children }: { children: ReactNode }) {
  const [preferences, setPreferences] = useState<EditorPreferences>(readStoredPreferences);

  useEffect(() => {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(preferences));
  }, [preferences]);

  const setFontSize = useCallback((fontSize: EditorFontSize) => {
    setPreferences((current) => ({ ...current, fontSize }));
  }, []);

  const setWrap = useCallback((wrap: boolean) => {
    setPreferences((current) => ({ ...current, wrap }));
  }, []);

  const reset = useCallback(() => setPreferences(defaultEditorPreferences), []);

  const value = useMemo(
    () => ({ ...preferences, setFontSize, setWrap, reset }),
    [preferences, reset, setFontSize, setWrap],
  );

  return (
    <EditorPreferencesContext.Provider value={value}>{children}</EditorPreferencesContext.Provider>
  );
}
