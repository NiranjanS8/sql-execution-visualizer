import { createContext, useContext } from "react";

export const EDITOR_FONT_SIZES = [12, 13, 14, 15] as const;
export type EditorFontSize = (typeof EDITOR_FONT_SIZES)[number];

export type EditorPreferences = {
  fontSize: EditorFontSize;
  wrap: boolean;
};

export const defaultEditorPreferences: EditorPreferences = {
  fontSize: 12,
  wrap: true,
};

export type EditorPreferencesContextValue = EditorPreferences & {
  setFontSize: (size: EditorFontSize) => void;
  setWrap: (wrap: boolean) => void;
  reset: () => void;
};

export const EditorPreferencesContext = createContext<EditorPreferencesContextValue | null>(null);

export function useEditorPreferences(): EditorPreferencesContextValue {
  const context = useContext(EditorPreferencesContext);
  if (!context) {
    throw new Error("useEditorPreferences must be used within an EditorPreferencesProvider");
  }
  return context;
}
