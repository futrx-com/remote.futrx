/** What a settings section can be found by. */
export interface SearchableSettingsSection {
  label: string;
  description: string;
  /** Titles and controls shown inside the section's page. */
  features: string[];
}

// "Two-factor" and "two factor" are the same search.
const normalize = (text: string) =>
  text
    .toLocaleLowerCase()
    .replace(/[\s-]+/g, " ")
    .trim();

/**
 * Null when the section does not match. Otherwise `feature` names what inside
 * the page matched, unless the section's own name already explains it.
 */
function match(
  section: SearchableSettingsSection,
  query: string,
): { feature?: string } | null {
  const words = normalize(query).split(" ");
  const contains = (text: string) => {
    const haystack = normalize(text);
    return words.every((word) => haystack.includes(word));
  };

  if (contains(section.label)) return {};
  const feature = section.features.find(contains);
  if (feature) return { feature };
  // Words spread over the section still count, e.g. "email password".
  const everything = [section.label, section.description, ...section.features];
  return contains(everything.join(" ")) ? {} : null;
}

export const settingsSearchService = { match };
